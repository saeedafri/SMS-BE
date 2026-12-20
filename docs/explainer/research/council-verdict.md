## Where the Council Agrees
- **Supply comes before strategy.** B, C, D and E each said, without prompting from the others, that nobody knows whether Relay holds a live SMPP bind that reaches real handsets. Until it does, Relay has no per-message cost, no delivery rate and no DLR quality to price on.
- **Relay can't take money yet.** B, C and D: there's no GST invoice, no GSTIN capture and no self-serve top-up. Indian businesses won't pay without a GST invoice.
- **Remove the simulated channels from the pitch.** WhatsApp and email are fakes. Claiming "omnichannel" with them makes buyers doubt everything else (B, C, D).
- **Delivery-only billing is a cost structure, not a slogan.** Price per delivered message = submit cost ÷ delivery rate + margin (C, E). Measure that before announcing a price.
- **Stay out of BFSI and government for now.** One Hostinger VPS won't pass their security reviews, and Airtel IQ already sells to them directly (B, C).
- **Throughput doesn't sell.** 13k msg/s means nothing to a buyer until a message reaches a phone.

## Where the Council Clashes
- **Retail sender vs. software vendor.** C and D say sell SMS to SMBs and D2C brands that MSG91 and Fast2SMS charge for failed messages. E says Relay is "software looking for supply": license it to aggregators and resellers who already hold binds, and don't fight Tanla and Route on their own ground. Both sides have a point. Retail is faster to start but depends on supply. Licensing avoids the supply problem but means long B2B sales cycles.
- **Keep or cap the promise.** A builds the whole business on outcome pricing ("sell verified logins"). B warns of adverse selection: the senders who gain most from refunds are the ones with dirty lists, so Relay would attract the traffic that loses it money. B wants a failure threshold or no promise at all. The disagreement comes down to the delivery rate nobody has measured yet.
- **Expansion vs. focus.** A wants Verify-as-outcome, a public Delivery Index and a reseller network starting in month one. All five reviewers called this premature: a Delivery Index with no traffic behind it is exactly the kind of hollow claim D warned about.

## Blind Spots the Council Caught
- **Abuse and SMS pumping.** Refunding failures and pricing OTPs by outcome make fraud cheaper. Fake sign-ups trigger OTPs that do get delivered and billed. Onboarding SMBs fast, with DLT set up by hand, brings in senders likely to spam.
- **Relay's own liability.** Relay sits in the DLT traceability chain. One misused header can lead to a 6-hour suspension, a cut bind or penalties passed down from operators. That means tenant KYC, content vetting, per-tenant send limits, and contracts that pass penalties on to the sender.
- **Working capital.** Operators bill on every submission and ask for security deposits. Relay holds prepaid wallets and owes refunds. Someone has to fund that gap.
- **Data protection.** The DPDP Act covers consent for imported contacts and Relay's duties as a data processor. Hosting location matters, and RBI localisation rules apply later for BFSI.
- **Regulatory standing.** Is Relay itself a registered telemarketer with operator agreements, or is it reselling another aggregator's route?

## The Recommendation
- **First customers:** SMB and D2C senders on MSG91 or Fast2SMS who already pay for failed SMS, sold founder-led through the founders' own network. Target 20 paying accounts by day 90. No BFSI or government.
- **Promise:** "We get you live on DLT, and you pay only for what reaches the phone, with the receipt to prove it." Sell it as an audit trail, not a discount. Put a calculator on the landing page that shows the money lost on failed messages.
- **Pricing:** set it only after measuring, at submit cost ÷ measured delivery rate + margin (around ₹0.20–0.22 if the C example holds). Include a fair-use failure threshold, for example refunds only below a 20% failure rate per campaign. Above that, bill at submission. That handles B's adverse selection without dropping the headline promise.
- **Channels:** SMS first, then RCS with SMS fallback as an upsell. Hide WhatsApp and email until real providers exist.
- **Motion:** founder-led sales, setting up each customer's DLT on a call, live within 48 hours. Offer the white-label licence (E) to one or two aggregators in parallel as a hedge, not as the main bet.
- **Build or fix, in this order:**
  1. One live bind, and 5,000 real messages across Jio, Airtel and Vi to measure delivered %, DLR latency and cost per submission.
  2. Confirm Relay's telemarketer and operator standing, and how it funds deposits and float.
  3. Tenant KYC, content vetting, per-tenant caps and OTP-pumping limits.
  4. Close the refund-path crash windows and set up nightly off-box Postgres backups.
  5. Razorpay wallet top-up.
  6. GSTIN capture and GST invoices.
  7. Multi-recipient API and campaigns by API key.
  8. Remove the fake channels from every page.
- **Don't build yet:** reseller backend, HLR, DND register client, Delivery Index, real WhatsApp.

## The One Thing to Do First
Get one live SMPP bind, either your own or through an aggregator. Send 5,000 real DLT-registered messages across Jio, Airtel and Vi, and write down three numbers: cost per submission, delivered %, and DLR latency. Every other decision depends on that spreadsheet.
