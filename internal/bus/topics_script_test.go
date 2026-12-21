package bus_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/saeedafri/sms-be/internal/bus"
)

const createTopics = "../../deploy/multinode/kafka/create-topics.sh"

// The bootstrap script creates topics on the production cluster; the
// catalogue is what the code publishes to and what EnsureTopics creates. A
// topic in one and not the other is a publish that fails on cutover day, or a
// retention nobody chose.
func TestCreateTopicsScriptMatchesTheCatalogue(t *testing.T) {
	raw, err := os.ReadFile(createTopics)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	start := strings.Index(body, "TOPICS='\n")
	end := strings.Index(body[start+len("TOPICS='\n"):], "'\n")
	if start < 0 || end < 0 {
		t.Fatal("no TOPICS='...' block in the script")
	}
	block := body[start+len("TOPICS='\n") : start+len("TOPICS='\n")+end]

	script := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) != 4 {
			t.Fatalf("script line %q is not: name cleanup retention_ms dlq", line)
		}
		script[f[0]] = strings.Join(f[1:], " ")
	}
	for _, spec := range bus.Catalogue {
		want := "compact - -"
		if !spec.Compacted {
			want = fmt.Sprintf("delete %d -", spec.Retention.Milliseconds())
			if spec.DeadLetter {
				want = strings.TrimSuffix(want, "-") + "dlq"
			}
		}
		if got := script[string(spec.Topic)]; got != want {
			t.Errorf("%s: script says %q, catalogue says %q", spec.Topic, got, want)
		}
		delete(script, string(spec.Topic))
	}
	for name := range script {
		t.Errorf("script creates %s, which is not in the catalogue", name)
	}
	if !strings.Contains(body, fmt.Sprintf("DLQ_RETENTION_MS=%d", bus.DeadLetterRetention.Milliseconds())) {
		t.Error("dead-letter retention differs between script and catalogue")
	}
}

// The script runs (dry) and names every topic with its dead-letter topic,
// prefixed, with the durability settings.
func TestCreateTopicsScriptDryRun(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	cmd := exec.Command(sh, createTopics)
	cmd.Env = append(os.Environ(), "DRY_RUN=1", "BOOTSTRAP=k1:9092", "PREFIX=prod.relay.")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
	for _, topic := range bus.AllTopics() {
		if !strings.Contains(string(out), "--topic prod.relay."+string(topic)+" ") {
			t.Errorf("dry run does not create prod.relay.%s", topic)
		}
	}
	if strings.Count(string(out), "--replication-factor 3") != len(bus.AllTopics()) ||
		strings.Count(string(out), "min.insync.replicas=2") != 2*len(bus.AllTopics()) {
		t.Errorf("durability settings missing from some topics:\n%s", out)
	}

	bad := exec.Command(sh, createTopics)
	bad.Env = append(os.Environ(), "DRY_RUN=1", "BOOTSTRAP=k1:9092", "RF=2", "MIN_ISR=3")
	if err := bad.Run(); err == nil {
		t.Error("script accepted MIN_ISR above RF")
	}
}
