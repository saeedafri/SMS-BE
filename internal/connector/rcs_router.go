package connector

import (
	"context"
	"sort"
	"strings"
	"sync"
)

// RCSGateway is one RCS operator: it sends and it answers reachability.
type RCSGateway interface {
	Connector
	RCSCapabilityChecker
}

// RCSRouter sends each RCS message through the operator the send path chose
// for it, from the accounts configured in the database.
//
// Submission.Carrier names the operator. The send path picks it from the
// operators the sender's agent is launched on, in route priority, so the router
// only dispatches; a message naming an operator with no active account is
// refused NO_RCS_CONNECTION rather than sent somewhere else.
//
// Each account paces and retries its own sends (rcs_account.go): a carrier's
// "too fast" pauses every sender on that account and the message is sent
// again, instead of being refused and refunded as it was until Dec 2026.
type RCSRouter struct {
	// Late receives the outcome of a message the router finished after its
	// caller stopped waiting: one the carrier throttled past the caller's
	// wait, sent again from the retry queue. Nil keeps every message inline,
	// and a message still throttled when its caller stops waiting is refused.
	// Wired to the receipt log's late path, as SMPP's LateSubmit is.
	Late func(LateSubmit)

	// NewLimiter builds the limiter of an account at its rate, keyed by the
	// account (its connection id). Nil uses NewLocalRateLimiter; a shared
	// limiter for several nodes plugs in here (see RateLimiter).
	NewLimiter func(key string, rate RCSRate) RateLimiter

	mu       sync.RWMutex
	accounts map[string]*rcsAccount // by operator name, upper case
	versions map[string]string

	retry laterQueue
}

func (r *RCSRouter) Name() string { return "rcs" }

// Empty reports that no operator is configured, which makes the registry treat
// RCS as having no gateway of its own.
func (r *RCSRouter) Empty() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.accounts) == 0
}

// For returns the operator's gateway.
func (r *RCSRouter) For(carrier string) (RCSGateway, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	account, ok := r.accounts[strings.ToUpper(carrier)]
	if !ok {
		return nil, false
	}
	return account.gateway, true
}

// accountFor is the account a message goes out on.
func (r *RCSRouter) accountFor(s Submission) (*rcsAccount, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	account, ok := r.accounts[strings.ToUpper(s.Carrier)]
	return account, ok
}

// Unpaced lists the accounts sending with no rate, by key, sorted: an
// operator whose TPS nobody has set, which the carrier will enforce with 429s.
func (r *RCSRouter) Unpaced() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var keys []string
	for _, account := range r.accounts {
		if account.rate.TPS <= 0 {
			keys = append(keys, account.carrier)
		}
	}
	sort.Strings(keys)
	return keys
}

// Rates is each account's pace, by account key (its connection id).
func (r *RCSRouter) Rates() map[string]RCSRate {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rates := make(map[string]RCSRate, len(r.accounts))
	for _, account := range r.accounts {
		rates[account.key] = account.rate
	}
	return rates
}

// Carriers lists the configured operators, sorted.
func (r *RCSRouter) Carriers() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	carriers := make([]string, 0, len(r.accounts))
	for carrier := range r.accounts {
		carriers = append(carriers, carrier)
	}
	sort.Strings(carriers)
	return carriers
}

func (r *RCSRouter) Health(ctx context.Context) Health {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.accounts) == 0 {
		return Health{Detail: "rcs: no operator accounts"}
	}
	health := Health{Healthy: true}
	details := make([]string, 0, len(r.accounts))
	for _, account := range r.accounts {
		h := account.gateway.Health(ctx)
		health.Healthy = health.Healthy && h.Healthy
		details = append(details, h.Detail)
	}
	sort.Strings(details)
	health.Detail = strings.Join(details, "; ")
	return health
}

func (r *RCSRouter) Submit(ctx context.Context, submissions []Submission) ([]Receipt, error) {
	grouped := map[*rcsAccount][]Submission{}
	var receipts []Receipt
	for _, s := range submissions {
		account, ok := r.accountFor(s)
		if !ok {
			receipts = append(receipts, Receipt{MessageID: s.MessageID, ErrorCode: "NO_RCS_CONNECTION"})
			continue
		}
		grouped[account] = append(grouped[account], s)
	}
	// Accounts in parallel: a page split across Jio and Airtel used to wait
	// for Jio's share before Airtel's started (carrier-apis.md §6 item 3).
	type answer struct {
		receipts []Receipt
		err      error
	}
	answers := make(chan answer, len(grouped))
	for account, batch := range grouped {
		go func() {
			got, err := r.submitAccount(ctx, account, batch)
			answers <- answer{got, err}
		}()
	}
	var failed error
	for range grouped {
		got := <-answers
		if got.err != nil && failed == nil {
			failed = got.err
		}
		receipts = append(receipts, got.receipts...)
	}
	if failed != nil {
		return nil, failed
	}
	return receipts, nil
}

// submitAccount sends one account's share of a batch. A gateway that sends one
// message per request is paced and retried here; any other is handed the
// batch as it is.
//
// The workers here only carry the batch: what bounds the account is its
// in-flight slots and rate, shared with every other caller, so the batch may
// start as many workers as the account allows at all. One campaign alone can
// then use the whole account, and many cannot exceed it.
//
// A message the router handed to its retry queue gets no receipt: it stays
// queued with its hold and its outcome arrives through Late, which is what
// every send loop already does for an SMPP message that waited for the bind.
func (r *RCSRouter) submitAccount(ctx context.Context, account *rcsAccount,
	batch []Submission) ([]Receipt, error) {

	sender, single := account.gateway.(rcsSender)
	if !single {
		return account.gateway.Submit(ctx, batch)
	}
	limit, _ := account.inFlight.snapshot()
	workers := min(len(batch), max(limit, rcsMinInFlight))

	results := make([]*Receipt, len(batch))
	jobs := make(chan int, len(batch))
	for i := range batch {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				receipt, handed := r.sendWithRetry(ctx, account, sender, batch[i])
				if !handed {
					results[i] = &receipt
				}
			}
		}()
	}
	wg.Wait()

	out := make([]Receipt, 0, len(batch))
	for _, receipt := range results {
		if receipt != nil {
			out = append(out, *receipt)
		}
	}
	// Without a late path a cancelled context leaves receipts that read as
	// "carrier declined", a silent and wrong answer: the batch fails instead,
	// as submitEach does. With one, every message not answered here is queued
	// and will be reported, so the receipts given are the whole truth.
	if r.Late == nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// InFlight is each account's in-flight bound and use, by account key: what
// an operator reads to see whether an account is the limit.
func (r *RCSRouter) InFlight() map[string][2]int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string][2]int, len(r.accounts))
	for _, account := range r.accounts {
		limit, inFlight := account.inFlight.snapshot()
		out[account.key] = [2]int{limit, inFlight}
	}
	return out
}

// RCSAccount is one account the router should hold: Version changes whenever
// its configuration does, and Build makes its gateway.
type RCSAccount struct {
	// ID names the account (its rcs_connections id); empty means the carrier.
	ID      string
	Carrier string
	Version string
	Build   func() (RCSGateway, error)
	// Rate is the account's contracted pace; zero TPS sends unpaced. A change
	// must change Version, which rebuilds the account.
	Rate RCSRate
}

func (r *RCSRouter) limiter(key string, rate RCSRate) RateLimiter {
	if r.NewLimiter != nil {
		return r.NewLimiter(key, rate)
	}
	return NewLocalRateLimiter(rate)
}

// Sync makes the router hold exactly these accounts. An account whose version
// is unchanged keeps its gateway, and with it the tokens that gateway has
// cached; the rest are built again. It returns the build error of each
// operator whose account could not be built, which is then left out.
func (r *RCSRouter) Sync(accounts []RCSAccount) map[string]error {
	r.mu.RLock()
	current, versions := r.accounts, r.versions
	r.mu.RUnlock()

	next := map[string]*rcsAccount{}
	nextVersions := map[string]string{}
	failures := map[string]error{}
	for _, account := range accounts {
		carrier := strings.ToUpper(account.Carrier)
		if live, ok := current[carrier]; ok && versions[carrier] == account.Version {
			next[carrier], nextVersions[carrier] = live, account.Version
			continue
		}
		gateway, err := account.Build()
		if err != nil {
			failures[carrier] = err
			continue
		}
		key := account.ID
		if key == "" {
			key = carrier
		}
		next[carrier] = newRCSAccount(key, carrier, gateway, account.Rate, r.limiter(key, account.Rate))
		nextVersions[carrier] = account.Version
	}
	r.mu.Lock()
	r.accounts, r.versions = next, nextVersions
	r.mu.Unlock()
	return failures
}

var _ RCSGateway = (*JioRCS)(nil)
