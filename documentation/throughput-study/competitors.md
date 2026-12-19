# Competitor and industry study: bulk SMS + RCS CPaaS in India

Researched 2026-12-20. Every claim carries a source URL. Labels used:

- **(vendor claim)**: the company says it about itself; nobody checked it independently.
- **(inferred)**: my own arithmetic or reasoning from the sources, not a published figure.
- **(unverified)**: I could not find a public source; treat as unknown.

Most CPaaS companies publish volume numbers but almost never publish their internal architecture. The tech-stack lines below come from the few engineering blogs, AWS case studies and job postings that exist. A job posting shows what a team uses, not necessarily what the SMS send path uses.

---

## 1. Summary table

| Competitor | SMS / RCS volume and TPS claims | Messaging / queue tech | Datastores | SMPP / carrier stack | India price (public) | Main sources |
|---|---|---|---|---|---|---|
| **Tanla** (Karix, Wisely, Trubloq; owns ValueFirst since 2023) | 800 bn+ interactions/yr (vendor claim); Trubloq DLT handles ~350 bn transactions/yr, "over a billion transactions a day" (2022); ~62-70% of India A2P SMS; ~35 bn RCS/yr ≈ 80% of India RCS (June 2026) | **Kafka** (ingest at "2000 to 4000 units of data ... per second", per a developer blog) | **Redis**; Azure (Wisely built with Microsoft); blockchain ledger for Trubloq | Java and C engineers; direct operator connections; Trubloq is the DLT platform several operators use | not public | [blog.tanla.com](https://blog.tanla.com/the-tanla-journey-how-this-indian-company-became-a-leader-in-cloud-based-communication-solutions), [tanla dev diaries](https://tanla.com/blog-posts/developer-diaries-crafting-scalable-solutions-for-enterprises), [telecomtalk RCS](https://telecomtalk.info/tanla-partners-airtel-to-enable-rcs-businesses/1008097/), [D&B 2022](https://www.dnb.co.in/file/publications/leading-mid-corporates-of-india-2022/29) |
| **Route Mobile** (Proximus Global) | 106.8 bn+ billable transactions FY22-23, 8.9 bn+/month; 180 bn+/yr (Dec 2025 release); 280+ direct operator connections; 19 data centres, 6 SMSCs | RabbitMQ and Kafka named in a Java job ad (third-party job site) | MySQL, Redis (same job ad) | **Owns SMSC products** (TeleDNA: SMSC, SMS hub, firewall); Route Shield SMS firewall; VMware Cloud on AWS | not public | [company profile](https://routemobile.com/company-profile/), [routemobile.com](https://routemobile.com/), [VMware case](https://www.vmware.com/resources/customers/route-mobile-sharpens-competitive-edge-with-vmware-solutions), [Java job](https://www.foundit.in/job/senior-software-developer-java-route-mobile-route-mobile-rml-bengaluru-bangalore-35735518) |
| **Kaleyra** (Tata Communications since Oct 2023) | ~26 bn billable SMS in 2020; 51.5 bn messages + 8.1 bn voice calls in 2022; API "5ms or less", 99.99% availability (vendor claim); min. 100 SMS/s in the Italian service charter | RabbitMQ / Kafka in job ads | not public | SMPP 3.4 server for customers, no submit_multi, multiple binds allowed | not public | [2020 results](https://www.businesswire.com/news/home/20210216005420/en), [Q4 2022 call](https://www.insidermonkey.com/blog/kaleyra-inc-nyseklr-q4-2022-earnings-call-transcript-1121344/), [SMS platform](https://www.tatacommunications.com/kaleyra/cpaas/sms-platform), [SMPP doc](https://kaleyra.freshdesk.com/support/solutions/articles/3000091795-introduction-to-smpp-interface), [charter](https://www.tatacommunications.com/legal/carta-dei-servizi-kaleyra) |
| **Gupshup** | 10 bn+ messages/month (all channels, AWS blog); SMS page says 9 bn+/month (vendor claim) | not public (Kafka only in an unattributed job ad) | **Amazon Redshift** for multi-tenant analytics, <15 min refresh; AWS | not public | not public; third-party estimate ₹0.10-0.18 per SMS (unverified) | [AWS Big Data blog](https://aws.amazon.com/blogs/big-data/how-gupshup-built-their-multi-tenant-messaging-analytics-platform-on-amazon-redshift), [estimate](https://codingclave.com/blog/gupshup-sms-pricing-india-2026) |
| **Infobip** | "over 1.2 billion transactions daily", up to 10 bn messages on a peak day; 4 bn A2P SMS/month in India in 2017 (~30% of India) | **Kafka: "800K messages/s"**; RabbitMQ also listed | MSSQL, PostgreSQL, MySQL, MongoDB, Cassandra, **ClickHouse**, Elasticsearch, Redis; 600+ TB working data; 660 DB servers | own platform; 40+ data centres, 1,300+ physical servers, 35K+ VMs, Kubernetes | calculator only, no ₹ rate | [infobip.com/infrastructure](https://infobip.com/infrastructure), [ShiftMag](https://shiftmag.dev/?p=6162), [India 2017](https://www.gsma.com/get-involved/gsma-membership/gsma_resources/infobip-delivers-one-third-a2p-sms-traffic-across-india/) |
| **Sinch** (owns ACL Mobile, India, since 2020) | ACL Mobile: 47 bn messages in the 12 months to March 2020 (India + SE Asia); Sinch India MD: 100 bn messages/yr; SMS "over five billion messages per month" (vendor claims, not reconciled) | not public | not public | direct carrier connections in 190+ countries | not public | [Sinch ACL release](https://sinch.com/news/sinch-expands-to-india-through-acquisition-of-acl-mobile/), [exchange4media](https://www.exchange4media.com/tech-talk-news/indias-communication-landscape-is-unique-its-not-one-market-its-many-markets-in-one-143382.html), [infrastructure](https://sinch.com/global-super-network) |
| **Twilio** (sold ValueFirst to Tanla in 2023) | ValueFirst: 42 bn SMS in its last fiscal year before 2021; Messaging data store: 450 M messages/day, 40,000 writes/s peak; 55 bn messages in Cyber Week 2022 (incl. email) | **Kafka** (message log pipeline); Segment pipeline ~1M msg/s through Kafka | MySQL (90 nodes, 260 TB, ~100 bn records) moved to **DynamoDB**; each record <1 KB | per-sender MPS limits; queue holds up to 4 hours | **$0.0832 per outbound segment** to India | [AWS DynamoDB blog](https://aws.amazon.com/blogs/database/how-twilio-modernized-its-messaging-postflight-service-data-store-with-amazon-dynamodb/), [ValueFirst](https://www.twilio.com/en-us/blog/company/news/twilio-acquires-valuefirst), [sale to Tanla](https://www.twilio.com/en-us/blog/company/news/tanla-to-buy-twilios-valuefirst-business), [queue docs](https://www.twilio.com/docs/messaging/guides/scaling-queueing-latency.md), [India price](https://www.twilio.com/en-us/sms/pricing/in) |
| **MSG91** (Walkover) | 1.6 bn+ SMS/month, 1 bn+ OTPs, 2.5 bn+ API calls/month (vendor claim); older article: 50 M+ messages/day | not public | **MongoDB** (moved from a relational DB) | not public | ₹0.25 → ₹0.16 per SMS by volume slab, + 18% GST (third-party reading of their price page) | [msg91.com](https://msg91.com/ae), [CIOL](https://www.ciol.com/walkover-web-solutions-migrates-to-mongodb-improves-messaging-capabilities), [pricing summary](https://echai.ventures/explore/tools/msg91) |
| **Netcore Cloud** (Pepipost email) | One campaign: ~435 M delivered over 4 days, peak ~200 M in 13 h, sender capped at ~4,000 TPS, ~10,000 TPS delivery webhooks | **Kafka, RabbitMQ, Redis as queue** (CTO, 2021); per-event-type pub/sub topics; in-memory queues | MongoDB (data lake), Elasticsearch, **Vertica** (real-time aggregation), MySQL (metadata) | **Go** for ingestion and send services; AWS Lambda; hybrid infra | not public | [Netcore tech blog](https://tech.netcorecloud.com/behind-the-scenes-at-netcore-designing-a-system-for-435-million-messages-and-10000-tps-events/), [AIM CTO interview](https://analyticsindiamag.com/ai-features/netcore-cloud-cto-bijal-sangavi-explains-its-tech-stack) |
| **Exotel** | ~200k transactions/minute across voice + messaging (~3.3k/s); 70 M+ conversations/day (job ads) | **Kafka**, Beanstalkd (job ads) | MySQL, Elasticsearch | Go, Java, PHP, Kubernetes; Go "Principal Engineer - Messaging" role | from **₹0.18/SMS at 100,000 SMS**, + GST; 2.5 paise DLT charge | [job ad](https://exotel.hire.trakstar.com/jobs/fk0p4eo), [Go messaging job](https://exotel.hire.trakstar.com/jobs/fk0zp3v), [SMS pricing](https://developer.exotel.com/docs/sms-support/sms-pricing) |
| **Airtel IQ** (operator CPaaS) | "10Bn+ enterprise messages every month"; IPPB case: 250 M messages/month, delivery within 15 s | not public | not public | operator-native; RCS API **default 40 TPS per customer ID**, raised on request | ~₹0.11 per RCS (one vendor page, unverified) | [IQ Gateway](https://www.airtel.in/b2b/iq-gateway), [IPPB case](https://assets.airtel.in/teams/simplycms/web/docs/IPPB-case-study.pdf), Airtel IQ RCS API document (local copy: `documentation/airtel/source/Airtel IQ - RCS API Documentation.docx`) |
| **Jio** (JioCX / Jio Business Messaging) | no public volume; projects 21 bn A2P RCS for India by 2029 | not public | not public | operator-native RCS + SMS | RCS from 1 Sep 2026: marketing ₹0.27-0.30, transactional ₹0.25, OTP ₹0.11-0.16 (was a flat ₹0.08-0.10) | [inc42](https://inc42.com/buzz/jio-introduces-new-rcs-business-messaging-rates-for-iphone-users-in-india/), [MEF](https://mobileecosystemforum.com/2026/09/14/jio-bring-rcs-business-messaging-to-iphones-in-india/), [Jio RCS](https://www.jio.com/business/services/cpaas/products/jiocx-rcs) |
| **Vi** (Vodafone Idea, RBM via Dotgo MaaP) | ~1 bn RCS/month (older press report, unnamed sources) | not public | not public | Dotgo MaaP + Google RBM | not public | [Communications Today](https://www.communicationstoday.co.in/?p=337559), [Dotgo + Vi](https://tele.net.in/dotgo-collaborates-with-vi-business-to-monetise-rbm-services-across-india/) |
| **Comviva** (Tech Mahindra; sells to operators) | SMSC licences from 100 to **70,000 TPS**; "40,000+ TPS A2P traffic" in one country (vendor claims) | not public | not public | own carrier-grade SMSC + AI SMS firewall | n/a (sells to operators) | [UNO](https://www.comviva.com/products-solutions/revtech/uno-messaging-solutions), [NGAGE brochure](https://comviva.com/wp-content/uploads/2024/07/Comviva-NGAGE-CNPaaS-Brochure.pdf) |
| **8x8** (Wavecell) | "over 3 billion messages ... per year" (vendor claim) | not public | not public | not public | not public | [8x8 CPaaS](https://cpaas.8x8.com/sg/why-8x8-cpaas/) |
| **Vonage** | **stopped domestic India SMS in March 2025**; international only | not public | not public | n/a | n/a | [Vonage support](https://api.support.vonage.com/hc/en-us/articles/204017423) |
| **Fast2SMS** | no volume claim | not public | not public | not public | **₹0.25 → ₹0.11/SMS** by recharge slab, + GST; no separate DLT scrub fee | [help page](https://www.fast2sms.com/help/?p=16670), [price page](https://fast2sms.com/pricing) |
| Mtalkz, Textlocal / IMImobile (Webex) | not researched in depth: no engineering or volume source found in the time available | – | – | – | Mtalkz has an RCS cost blog | [mtalkz RCS cost](https://www.mtalkz.com/blog/rcs-business-messaging-cost-india) |

---

## 2. Notes per competitor

### Tanla Platforms (Karix, Wisely, Trubloq, ValueFirst)
- The biggest player. Trubloq is the blockchain DLT platform that several Indian operators use for TRAI scrubbing; Tanla puts it at ~350 bn transactions a year ([Tanla blog](https://blog.tanla.com/the-tanla-journey-how-this-indian-company-became-a-leader-in-cloud-based-communication-solutions)). A 2022 D&B profile says "over a billion transactions a day" ([D&B](https://www.dnb.co.in/file/publications/leading-mid-corporates-of-india-2022/29)). Its share of India A2P SMS is given as about 62% to 70% in different sources ([dcf-analysis](https://dcf-analysis.com/blogs/history/tanlans)).
- RCS: about 35 bn RCS a year, "nearly 80% of India's total RCS traffic", with a target of 100 bn in two years after the Airtel MaaP deal (June 2026) ([telecomtalk](https://telecomtalk.info/tanla-partners-airtel-to-enable-rcs-businesses/1008097/), [MEF](https://mobileecosystemforum.com/2026/06/25/rcs-in-india-bharti-airtel-adds-a-maap/)).
- Stack (developer blog): Java (SMS and email platforms), C, **Kafka** for intake and buffering ("we send 2000 to 4000 units of data to the platform per second"), traffic split into priorities and servers, **Redis** for horizontal scale. Email went from 15 M to 60 M a day, 8 M an hour at peak ([Tanla dev diaries](https://tanla.com/blog-posts/developer-diaries-crafting-scalable-solutions-for-enterprises)). Wisely is "built on a fully scalable cloud-based architecture in partnership with Microsoft", with modules for routing, **TPS management**, a revocation DB and a blockchain ledger ([Wisely core stack](https://tanla.com/platform/wisely/core-stack)).
- Owns ValueFirst since 3 July 2023 ([Twilio](https://www.twilio.com/en-us/blog/company/news/tanla-to-buy-twilios-valuefirst-business)).

### Route Mobile (Proximus Global)
- 106.8 bn+ billable transactions in FY22-23 (8.9 bn+/month), 280+ direct operator connections, 19 data centres and 6 SMSCs ([company profile](https://routemobile.com/company-profile/)). The site says 180 bn+ transactions a year as of the December 2025 quarter ([routemobile.com](https://routemobile.com/)).
- Owns telecom-side products: TeleDNA (SMSC, MMSC, SMS hub, firewall), 365squared (firewall, analytics) and Route Shield ([company profile](https://routemobile.com/company-profile/), [SMSC page](https://routemobile.com/?p=13037)).
- Infrastructure: VMware Cloud on AWS ([VMware](https://www.vmware.com/resources/customers/route-mobile-sharpens-competitive-edge-with-vmware-solutions)); an IDC report on its AWS modernisation is paywalled ([AWS/IDC](https://aws.amazon.com/resources/analyst-reports/idc/route-mobile-limited-modernization-with-aws)).
- A Java job ad on a third-party job site lists SMPP, RabbitMQ, Kafka, MySQL and Redis ([foundit](https://www.foundit.in/job/senior-software-developer-java-route-mobile-route-mobile-rml-bengaluru-bangalore-35735518)). That it is Route Mobile's ad is likely but not certain.
- Public GitHub org has an RCS sample repo `routemobile/RCS-Business-Messaging-API` (Agent Reach, see section 6).

### Kaleyra (Tata Communications)
- ~26 bn billable SMS in 2020 ([BusinessWire](https://www.businesswire.com/news/home/20210216005420/en)); 51.5 bn messages and 8.1 bn voice calls in 2022 ([Q4 2022 call](https://www.insidermonkey.com/blog/kaleyra-inc-nyseklr-q4-2022-earnings-call-transcript-1121344/)). Tata Communications completed the acquisition on 5 Oct 2023 ([Tata](https://www.tatacommunications.com/press-release/tata-communications-completes-acquisition-kaleyra-leading-global-cpaas-platform-player)).
- SMPP 3.4 server for customers, no `submit_multi`, multiple binds per client ([Kaleyra SMPP](https://kaleyra.freshdesk.com/support/solutions/articles/3000091795-introduction-to-smpp-interface)). Contractual floor of "100 SMS per second, dependent on operator conditions" in the Italian service charter ([charter](https://www.tatacommunications.com/legal/carta-dei-servizi-kaleyra)).
- Job ads mention RabbitMQ and Kafka, Java/Spring, PHP (Laravel), Node.js ([cutshort](https://cutshort.io/company/kaleyra)).

### Gupshup
- "over 10 billion messages per month" across 30+ channels; Redshift for multi-tenant analytics with incremental materialized views, elastic resize for reprocessing, refresh under 15 minutes ([AWS](https://aws.amazon.com/blogs/big-data/how-gupshup-built-their-multi-tenant-messaging-analytics-platform-on-amazon-redshift)).
- No public engineering blog; StackShare lists no tools ([StackShare](https://stackshare.io/companies/smsgupshup)). Job ads are Java-centric ([Wellfound](https://wellfound.com/jobs/740200-software-engineer-java-2-5-years)).

### Infobip (the best-documented stack)
- Its infrastructure page: "over 1.2 billion transactions daily", **"800K messages/s through Kafka"**, 600+ TB working data, 660 relational DB servers with 5,500 databases, 1,300+ physical servers, 35K+ VMs, 40+ data centres grouped into DR regions, 1,000+ deployments a day. Data tech: MSSQL, PostgreSQL, MySQL, MongoDB, Cassandra, **ClickHouse**, Elasticsearch, Kafka, Redis, RabbitMQ. Observability: Prometheus, Grafana, Graylog, InfluxDB, OpsGenie ([infobip.com/infrastructure](https://infobip.com/infrastructure)).
- Up to 10 bn messages on a peak day; ~2,000 microservices ([ShiftMag](https://shiftmag.dev/?p=6162)).
- India: 4 bn A2P SMS/month in 2017, about 30% of India's A2P traffic then ([Infobip news](https://infobip.com/news/infobip-delivers-one-third-of-all-a2p-sms-traffic-across-india)).

### Sinch
- Bought ACL Mobile in 2020 for INR 5,350 M; ACL delivered 47 bn messages in the 12 months to March 2020 ([Sinch](https://sinch.com/news/sinch-expands-to-india-through-acquisition-of-acl-mobile/)). The India MD says 70+ Indian banks use Sinch ([exchange4media](https://www.exchange4media.com/tech-talk-news/indias-communication-landscape-is-unique-its-not-one-market-its-many-markets-in-one-143382.html)). No public stack.

### Twilio
- Messaging "Postflight" store: Kafka topic → transform service → sharded MySQL (90 nodes, 260 TB, ~100 bn records, each record <1 KB, 450 M messages/day, 40k writes/s peak), replaced by DynamoDB; Black Friday 2020 delays of 10-19 h went to zero; $2.5 M/yr saved ([AWS](https://aws.amazon.com/blogs/database/how-twilio-modernized-its-messaging-postflight-service-data-store-with-amazon-dynamodb/), read with Agent Reach).
- (inferred) 260 TB / ~100 bn records ≈ 2.6 KB stored per message including indexes, replicas and history.
- Throughput is set per sender type (Account-Based Throughput); excess segments are queued for up to 4 hours ([Twilio Cyber Week](https://twilio.com/blog/twilio-sendgrid-and-messaging-delivered-over-cyber-week), [queue docs](https://www.twilio.com/docs/messaging/guides/scaling-queueing-latency.md)).
- India list price $0.0832 per segment ([Twilio pricing](https://www.twilio.com/en-us/sms/pricing/in)), about ₹7 (inferred), which shows Twilio is no longer a domestic bulk player since selling ValueFirst.

### MSG91
- 1.6 bn+ SMS/month, 1 bn+ OTPs (vendor claim) ([msg91.com](https://msg91.com/ae)); moved to MongoDB, "more than 50 million mobile messages per day" (undated) ([CIOL](https://www.ciol.com/walkover-web-solutions-migrates-to-mongodb-improves-messaging-capabilities)). Price ₹0.25 → ₹0.16 per SMS by slab ([echai](https://echai.ventures/explore/tools/msg91)). Publishes DLT scrubbing rules ([MSG91 help](https://msg91.com/help/MSG91/dlt-template-scrubbing-filtering-rules)).

### Netcore Cloud: the closest public design to Relay
- A Go send service capped at ~4,000 TPS to respect external API limits, producers at ~5,000 TPS feeding **local in-memory queues**, ~10,000 TPS of delivery webhooks with **a separate pub/sub topic per event type**, 8,000 DB writes/s tested, 20,000 TPS webhook stress test with k6, pprof profiling ([Netcore tech blog](https://tech.netcorecloud.com/behind-the-scenes-at-netcore-designing-a-system-for-435-million-messages-and-10000-tps-events/)). The article gives both 665 M and 435 M as the total, without explaining the gap.
- 2021 stack: Go + AWS Lambda ingest, Kafka + RabbitMQ + Redis queues, MongoDB, Elasticsearch, Vertica, MySQL ([AIM](https://analyticsindiamag.com/ai-features/netcore-cloud-cto-bijal-sangavi-explains-its-tech-stack)).

### Exotel
- Job ads: Golang, Java, PHP, MySQL, Kafka, Kubernetes, Beanstalkd, Elasticsearch; "approximately 200k transactions per minute" across voice and messaging ([Exotel jobs](https://exotel.hire.trakstar.com/jobs/fk0p4eo)). SMS from ₹0.18 at 100k volume ([Exotel pricing](https://developer.exotel.com/docs/sms-support/sms-pricing)).

### Operators: Airtel IQ, Jio, Vi
- Airtel IQ: 10 bn+ enterprise messages a month ([Airtel](https://www.airtel.in/b2b/iq-gateway)). Airtel's RCS API document (in this repo) says: "By default, all new accounts are allocated a baseline throughput of 40 TPS per customer ID", with HTTP 429 above that and increases on request.
- Jio: new RCS tariffs from 1 Sep 2026, tiered by category ([inc42](https://inc42.com/buzz/jio-introduces-new-rcs-business-messaging-rates-for-iphone-users-in-india/)). MoEngage says RCS marketing went from ~6-7 paise to ~20-25 paise ([MoEngage](https://www.moengage.com/blog/rcs-and-whatsapp-pricing-changes-2026/)).
- Vi: RBM through Dotgo MaaP ([tele.net](https://tele.net.in/dotgo-collaborates-with-vi-business-to-monetise-rbm-services-across-india/)).

### Others
- Comviva sells operator SMSCs licensed from 100 to 70,000 TPS ([Comviva UNO](https://www.comviva.com/products-solutions/revtech/uno-messaging-solutions)). This is the ceiling of a whole operator's SMSC, which helps size what one aggregator can expect to get.
- Vonage: domestic India SMS stopped March 2025 ([Vonage](https://api.support.vonage.com/hc/en-us/articles/204017423)).

---

## 3. Open-source building blocks

| Project | Language / architecture | Throughput evidence | Source |
|---|---|---|---|
| **Jasmin** (`jookies/jasmin`, 1,220 stars, Python, active) | Python on Twisted; "Based on AMQP broker for store&forward" (RabbitMQ), "Redis for in-memory DLR tracking and billing"; routing: simple, round-robin, failover, HLR lookup, least-cost; per-user throughput limits | No official benchmark. A mailing-list user found it hard to get past ~3,000 msg/s; raw RabbitMQ did 25k+ PDU/s (anecdotal) | [README via Agent Reach](https://github.com/jookies/jasmin), [docs](https://docs.jasminsms.com/en/latest/architecture/index.html), [mailing list](https://groups.google.com/g/jasmin-sms-gateway/c/OscMYeBZ0fg) |
| **Kannel** (bearerbox + smsbox, C) | bearerbox holds SMSC links, smsbox handles HTTP; per-SMSC `throughput` setting | Users report 200-600 msg/s per instance; configs throttle binds at 45-50 TPS; "the main limiting factor is the mobile operators" (anecdotal) | [kannel users list](https://www.mail-archive.com/users@kannel.org/msg30231.html), [list 2](https://mail-archive.com/users@kannel.org/msg30220.html) |
| **OpenSMPPBox / ksmppd** | SMPP server boxes on top of Kannel's gwlib | ksmppd: "processes 1534 messages per second" on a Core i5 3.2 GHz | [ksmppd](https://github.com/kneodev/ksmppd) |
| **Cloudhopper SMPP** (Java, Netty; maintained by Fizzed; Twitter archive repo archived) | NIO via Netty, configurable window per session, async futures; "Twitter exclusively relies on this library for its global SMS infrastructure" | No msg/s figure; "thousands of binds/connections using minimal resources" | [fizzed/cloudhopper-smpp](https://github.com/fizzed/cloudhopper-smpp) |
| **linxGnu/gosmpp** (Go, 199 stars, Apache-2.0, pushed Jul 2026) | Relay's SMPP library | no benchmark in the README | Agent Reach `github read linxGnu/gosmpp` |
| **Melrose Labs SMSC simulator** | open-source C++ simulator (MIT, last push 2023); hosted dedicated version | dedicated instance: "up to 10,000 SMS per second", 250 binds per IP (vendor claim) | [GitHub](https://github.com/melroselabs/smpp-smsc-simulator), [AWS Marketplace](https://aws.amazon.com/marketplace/pp/prodview-3knwtyb3lj75g) |
| SMPP load tools | `Auron-Software/AuSmppSimulator`, `peritotr/smpp-tester` (load tester + SMSC sim, pushed Dec 2026), `veoo/smpperf` (Go), `ten0s/smppload`, `smscsim` (Cloudhopper-based) | tools, no claims | Agent Reach search "smpp load test", [smppload](https://github.com/ten0s/smppload) |
| Kafka-based OSS gateways | e.g. `amiiirdara/sms-gateway` "Multi-tenant SMS Gateway (Go, Kafka, Redis, Postgres, ClickHouse)", `magomed-gadzhiev/sms` (Go, Kafka) | hobby-scale, 0 stars, not evidence of anything at scale | Agent Reach search "sms gateway kafka" |
| Google RBM client libraries | `google-business-communications/*` Node, Java; `rbm-java-cap-check` for capability checks | n/a | Agent Reach search "RCS business messaging" |

Takeaway (inferred): no open-source gateway publishes a figure near 10k msg/s for a single node. Relay's measured ~17k msg/s against a fake SMSC is already above every public OSS figure found. Software is not where Relay is behind; carrier capacity, redundancy and product breadth are.

---

## 4. Industry facts for the 100 crore (1 bn) messages/day target

### 4.1 How big is India's whole market?
- **TRAI, 21 May 2026: 2.30 bn commercial SMS per day on average** (34.67% of 6.63 bn outgoing SMS/day); 60 M/day (2.61%) blocked by DLT for DND ([TRAI presentation at BEREC](https://www.berec.europa.eu/index%2ephp/system/files/2026-05/5_Sanjay_KUMAR_TRAI.pdf), text extracted locally).
- Older estimates: ~1.3 bn/day after the 2020 price rise ([IBEF](https://www.ibef.org/news/commercial-sms-traffic-grows-by-upto-20-despite-recent-price-hike-by-telcos)); 1.5-1.7 bn/day in Dec 2024 (search summary of [indiantelevision](https://indiantelevision.com/?p=211033), not read in full).
- RCS: Tanla says ~35 bn/yr in India (~96 M/day, inferred) ≈ 80% of India's RCS traffic ([telecomtalk](https://telecomtalk.info/tanla-partners-airtel-to-enable-rcs-businesses/1008097/)). So all of India's A2P RCS is about 120 M/day (inferred: 96 M / 0.8).
- **(inferred)** 1 bn SMS/day would be **~43% of all Indian commercial SMS**, which is Tanla-scale. Tanla's Trubloq handled about 1 bn transactions/day in 2022. **1 bn RCS/day is ~8x all A2P RCS sent in India today**, so the RCS target is limited by the market, not by software.

### 4.2 Operator throughput (TPS) limits
- **Airtel IQ RCS: 40 TPS per customer ID by default**, raised on request, HTTP 429 above it (Airtel IQ RCS API document, in this repo at `documentation/airtel/source/`). (inferred) 40 TPS × 86,400 s = 3.46 M/day per customer ID; 1 bn/day would need ~290 customer IDs at default, or a negotiated ~11.6k TPS.
- Google RBM: 60 messages per minute **per conversation**; reach caps per user over 28 days depend on agent reputation; Google publishes no per-agent TPS figure ([Google RBM best practices](https://developers.google.com/business-communications/rcs-business-messaging/guides/learn/best-practices), [high-volume guide](https://developers.google.com/business-communications/business-messages/guides/how-to/qa/high-volume)).
- **SMPP per-bind TPS granted by Indian operators: unverified, not published.** Every search came back with nothing public; it is set in private interconnect agreements. Kannel configs posted publicly throttle binds at 45-50 TPS ([kannel list](https://www.mail-archive.com/users@kannel.org/msg30231.html)); Kaleyra's contractual floor is 100 SMS/s ([charter](https://www.tatacommunications.com/legal/carta-dei-servizi-kaleyra)); a whole operator SMSC is licensed at 100-70,000 TPS ([Comviva](https://www.comviva.com/products-solutions/revtech/uno-messaging-solutions)). (inferred) At 25k msg/s in the promo window, Relay would need roughly 250 binds at 100 TPS each, spread across operators.

### 4.3 DLT scrubbing and sending windows
- Scrubbing latency: **no public figure** (unverified). Sources only describe the checks: entity, header, template match, consent ([Telerivet](https://www.telerivet.com/blog/india-sms-compliance-trai-dlt-registration-and-tcccpr-guide), [Exotel DLT](https://developer.exotel.com/docs/sms-support/what-is-dlt)).
- Promotional window: 10:00-21:00 to non-DND numbers per MSG91 ([MSG91](https://msg91.com/help/MSG91/dlt-template-scrubbing-filtering-rules)); VIDEOCON error code 651 "Block promo hours (9PM to 10AM)" (`documentation/videocon/error-codes.md`). Messages outside the window are dropped, not queued ([Telerivet](https://www.telerivet.com/blog/india-sms-compliance-trai-dlt-registration-and-tcccpr-guide)).
- Since May 2025, operators add a one-letter category suffix to every header during scrubbing; templates inactive for 90 days are deactivated (TRAI TCCCPR 2nd Amendment 2025, [PDF](https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf), text extracted locally).

### 4.4 Log retention: how long must records be kept?
- **TRAI TCCCPR (2nd Amendment, Feb 2025)**: Access Providers must keep UCC_Detect "activity logs and system trails ... online for a minimum period of two years" ([TRAI PDF](https://trai.gov.in/sites/default/files/2025-02/Regulation_12022025.pdf)). This binds operators, not aggregators directly.
- **DoT Unified Licence amendment, 21 Dec 2021**: licensees must keep commercial records / CDR / IPDR for **2 years** (was 1) ([DoT](https://dot.gov.in/circulars/amendment-unified-license-ul-agreement-change-time-period-storage-call-detail-record-cdr)). Applies to licensees (operators, VNOs).
- **A rule fixing retention for aggregators / telemarketers: not found (unverified).** (inferred) Operator contracts usually pass these duties down, so plan for **2 years of message metadata**, and confirm with the Airtel and VIDEOCON agreements.

### 4.5 Storage per message (published data points)
- Twilio: each message-log record <1 KB; 100 bn records in 260 TB of MySQL ([AWS](https://aws.amazon.com/blogs/database/how-twilio-modernized-its-messaging-postflight-service-data-store-with-amazon-dynamodb/)), ≈ 2.6 KB per message stored (inferred).
- Infobip: 600+ TB of working data ([Infobip](https://infobip.com/infrastructure)).
- **(inferred, arithmetic)** 1 bn messages/day × even 100 bytes compressed = 100 GB/day; × 1 KB raw = 1 TB/day. Storing 1 bn messages in "under 1 GB" means ≤1 byte per message, and "under 1 MB" means 0.001 byte per message. Neither is physically possible if each message is kept as a row. Below 1 GB a day is only possible with aggregates (counters) instead of per-message rows, which TRAI/DoT retention rules make unlikely to be acceptable. Realistic floor with ClickHouse compression: tens of GB per day.

---

## 5. Where Relay lags, and what to improve (ranked)

Relay's software throughput (~17k msg/s across 10 campaigns, measured against a fake SMSC) is **already above every open-source and most published competitor per-node numbers** (Netcore runs a 4k TPS sender; Tanla Kafka ingest 2-4k/s; Kannel a few hundred/s). The gaps are elsewhere:

| # | Gap | Why it matters (evidence) | Effort guess |
|---|---|---|---|
| 1 | **Carrier capacity: binds, TPS grants, RCS customer IDs** | 1 bn/day needs ~11.6k TPS average, ~25k in the promo window. Airtel RCS gives 40 TPS per customer ID by default; Indian SMPP per-bind TPS is private and typically tens to hundreds. Competitors run 280+ direct connections (Route Mobile). This is the real bottleneck, not CPU. | Commercial, weeks to months; small code work (many binds per operator, TPS-aware scheduler) |
| 2 | **Single VPS = single point of failure; no HA or DR** | Infobip groups ≥2 locations per region with automatic failover; Kaleyra sells 99.99%. One Hostinger box loses all binds and the journal if the host dies. | L: second node, Postgres replica, ClickHouse replica, bind failover |
| 3 | **No durable message bus or horizontal scale-out** | Infobip (Kafka 800K msg/s), Twilio (Kafka → DB), Tanla (Kafka), Exotel, Netcore, Kaleyra job ads all use Kafka/RabbitMQ. The fsync'd journal is fine on one node, but it cannot spread binds across nodes or replay to a new consumer. Option: Redpanda / NATS JetStream / Kafka with a partition per operator or tenant. | L |
| 4 | **Storage and retention plan** | 2-year retention (DoT / TRAI-derived) at 1 bn/day is ~730 bn rows (inferred). Twilio needed 260 TB for 100 bn records. Needs ClickHouse TTL tiers (hot 30-90 d, cold to S3/object storage), narrow codecs, no body text after N days, cost model. | M |
| 5 | **Event-stream isolation for DLRs/webhooks** | Netcore's main lesson: give each event type its own stream so a backlog of "read" receipts does not delay "delivered"; DLR traffic ran 2.5x send traffic (10k vs 4k TPS). | S-M |
| 6 | **Observability** | Infobip runs Prometheus, Grafana, Graylog and OpsGenie; Netcore profiled with pprof under k6 load. Per-bind TPS, window use, DLR lag and 429 rate need dashboards and alerts. | S-M |
| 7 | **Smart routing / LCR / failover across operators** | Jasmin ships round-robin, failover, HLR and least-cost routing out of the box; Wisely has a routing engine and TPS management. | M |
| 8 | **RCS → SMS fallback and capability check** | Google ships a capability-check sample (`rbm-java-cap-check`); RCS reach is small (≈120 M/day nationally, inferred), so fallback decides delivery. | M |
| 9 | **WhatsApp channel** | Gupshup, MSG91, Route Mobile, Tanla, Infobip, Exotel all sell it; it competes with RCS on price (WhatsApp marketing ~₹1.09 vs RCS ₹0.27-0.30, per [MoEngage](https://www.moengage.com/blog/rcs-and-whatsapp-pricing-changes-2026/)). | L |
| 10 | **Fraud / AIT / SMS firewall, URL whitelisting** | Route Shield, Comviva AI firewall, TRAI's URL/APK/callback-number whitelisting push (TRAI 2026 deck). | M-L |
| 11 | **OTP / verify product** | MSG91 claims 1 bn+ OTPs/month; Jio prices OTP RCS separately (₹0.11-0.16). *(Correction, verified in code: each bind already splits its TPS into priority and bulk tokens, `internal/connector/smpp.go:596`; what is missing is a product around it, not the lane.)* | S-M |
| 12 | **Realistic load testing** | The 17k msg/s was measured against a fake SMSC *(correction: with a 30 ms submit delay and 2 s receipts, but no throttling, no real DLT scrubbing and no webhooks)*. Repeat with a simulator that adds latency, window limits and throttle errors (e.g. `smpp-tester`, Melrose Labs). | S |
| 13 | **Compliance updates** | Header category suffix (May 2025), 90-day template deactivation, URL whitelisting; promo window enforced before submit to avoid paid drops. | S |

---

## 6. Agent Reach commands run

All GitHub calls went through the public `github-api` backend (`gh` is not installed). After about 12 calls, GitHub returned `RATE_LIMITED` ("60/hour without a token"); I stopped the remaining loop and used no Agent Reach GitHub calls after that.

| Command | Result |
|---|---|
| `agent-reach github search "SMPP gateway" --limit 8` | ok: jookies/jasmin (1,220★), melroselabs/smpp-smsc-simulator, jasmin-web-panel, Arad.SMS.Gateway … |
| `agent-reach github search "SMPP server go" --limit 8` | ok: small Go SMPP servers (go-smpp, gosmpp forks, android-sms-gateway/smpp-server, skill215/smppkit) |
| `agent-reach github search "jasmin sms gateway" --limit 8` | ok: jasmin, playsms (898★), jasmin GUIs |
| `agent-reach github search "cloudhopper smpp" --limit 8` | ok: twitter-archive/cloudhopper-smpp (385★, archived), smscsim, bassrehab/smpp-core (Java 21 rewrite) |
| `agent-reach github search "RCS business messaging" --limit 8` | ok: Google RBM Node/Java libraries, routemobile/RCS-Business-Messaging-API |
| `agent-reach github search "A2P SMS India DLT" --limit 8` | ok, 0 items |
| `agent-reach github search "gupshup" --limit 8` | ok: only unofficial wrappers and unrelated repos |
| `agent-reach github search "kaleyra" --limit 8` | ok: kaleyra/kaleyra-java (REST client), Kaleyra video SDKs |
| `agent-reach github search "routemobile" --limit 8` | ok: only unrelated / personal repos |
| `agent-reach github search "infobip smpp" --limit 8` | ok, 0 items |
| `agent-reach github read jookies/jasmin` | ok: README (AMQP store-and-forward, Redis DLR/billing, Twisted, routing types) |
| `agent-reach github read twitter-archive/cloudhopper-smpp` | ok: moved to fizzed/cloudhopper-smpp |
| `agent-reach github read linxGnu/gosmpp` | ok: 199★, Apache-2.0, pushed 2026-07-13 |
| `agent-reach github read melroselabs/smpp-smsc-simulator` | ok: MIT, C++, last push 2023-07 |
| `agent-reach read <AWS Twilio DynamoDB blog URL>` (web channel) | ok: full article text (WebFetch had returned only navigation) |
| `agent-reach github search "sms gateway kafka" --limit 8` | ok: hobby Go/Java Kafka gateways |
| `agent-reach github search "smpp load test" --limit 8` | ok: AuSmppSimulator, peritotr/smpp-tester, veoo/smpperf … |
| `agent-reach github search` "jsmpp", "kannel", "msg91", "exotel", "tanla", "netcore", "sinch smpp", "smpp simulator" | **failed: RATE_LIMITED** (GitHub 60/hour unauthenticated) |
| `agent-reach github read fizzed/cloudhopper-smpp` | **failed: RATE_LIMITED** (read through WebFetch instead) |
| `agent-reach github read kneodev/ksmppd` | not run (loop stopped after the rate limit; read through WebFetch instead) |

Raw JSON outputs are in the session scratchpad and are not kept in the repo.

## 7. What could not be verified
- SMPP TPS per bind granted by Airtel, Jio, Vi or BSNL to aggregators (private contracts).
- DLT scrubbing latency in milliseconds.
- A TRAI or DoT retention period that applies directly to aggregators (only the operator-side 2-year rules were found).
- Internal stacks of Gupshup, Sinch, Route Mobile (beyond job ads), MSG91 (beyond MongoDB), Airtel IQ and Jio.
- Official India per-message prices of Gupshup, Route Mobile, Kaleyra, Sinch and Infobip (quote-only).
