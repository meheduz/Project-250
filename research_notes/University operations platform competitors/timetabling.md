# University Course Timetabling & Academic Scheduling Competitors (as of Dec 2026)

Method note: a short pass of about 9 web searches. Ownership facts come from search results that cite press releases and M&A databases. Items marked "(background knowledge, unverified)" are from prior knowledge, not checked in this pass. The writer should treat them as lower confidence.

## Which products lead, and current ownership/status

### Takeaway
None of the major vendors was acquired in 2025–2026. Ownership changed in 2020–2023: TimeEdit to Monterro (2020), Scientia to TechnologyOne (2021), Semestry to Tribal (2021), Celcat to Kinetic/Volaris (2023). CollegeNET (Series25/25Live) moved PE owners in March 2025. Coursedog keeps acquiring adjacent tools (ClassRanked, April 2026). Infosilem now sits under Berger-Levrault.

### Cited Findings
- **Ad Astra (aais.com):** no 2025–2026 acquisition found; still independent. Claims 550+ institutions. Products include Essential Scheduling and Student-Centered Scheduling. Announced a curriculum/catalog-to-scheduling partnership with Kuali in April 2025. Also integrates with Jenzabar. — [Kuali](https://www.kuali.co/post/ad-astra-and-kuali-announce-strategic-partnership); [aais.com](https://www.aais.com/higher-ed-scheduling-solutions); [Jenzabar integration](https://www.aais.com/solutions-integrations/jenzabar)
- **Infosilem:** now owned by Berger-Levrault (France). Sold as "INFOSILEM Academic", a course scheduling suite marketed as used in higher ed for 30+ years. Users include SFU, Capilano U and Medicine Hat College (Canada), and Universidad del Norte (Colombia). — [Berger-Levrault product](https://www.berger-levrault.com/ca/en/product/course-scheduling-software-infosilem-academic/); [SFU](https://sfu.teamdynamix.com/TDClient/255/ITServices/Requests/Service/2420/Infosilem); [Medicine Hat case](https://berger-levrault.com/us/testimony/medicine-hat-college)
- **Coursedog:** JMI Equity invested $90M (March 2023). Acquired ClassRanked (course evaluations) around April 2026, folding it into its "Assessment Cloud". — [Mergerlinks](https://app.mergerlinks.com/transactions/2023-03-29-coursedog); [EdTech Chronicle](https://edtechchronicle.com/coursedog-acquires-classranked-to-connect-ai-driven-course-evaluations-across-academic-operations/)
- **CollegeNET (Series25 / 25Live):** Rubicon Technology Partners took a majority stake from Peak Rock Capital on March 4, 2025. Series25 is described as patented all-in-one academic class, meeting and conference room scheduling. 25Live is delivered as SaaS. — [BusinessWire](https://www.businesswire.com/news/home/20250304121164/en/CollegeNET-Announces-Majority-Investment-from-Rubicon-Technology-Partners); [25Live flyer 2026](https://collegenet.com/hubfs/Fliers/25Live%20Flyer%202026-1.pdf)
- **Scientia (Syllabus Plus / Enterprise Timetabler):** TechnologyOne (Australia) bought it in 2021 for about $16.6M. — [CB Insights](https://www.cbinsights.com/company/scientia)
- **Semestry (TermTime):** Tribal Group acquired it in 2021, dated by one profile to April 2021. — [CB Insights compare](https://www.cbinsights.com/compare/semestry-vs-timeedit)
- **CELCAT:** acquired by Kinetic (a Volaris Group company) in January 2023. A UK award notice shows a Celcat Timetabler contract starting 1 Nov 2025. — [Volaris](https://www.volarisgroup.com/?p=11369); [Volaris case](https://net.volarisgroup.com/success-stories/celcat)
- **TimeEdit (Sweden):** Monterro took a majority stake on 30 Nov 2020, with no later sale found. Ellucian announced a strategic partnership with TimeEdit on 8 July 2025. In the UK it won Coventry University (2025–2028, £470,195 ex VAT) and Leeds Beckett (April 2025). — [Mergr](https://mergr.com/monterro-acquires-timeedit); [CB Insights](https://www.cbinsights.com/company/timeedit); [Coventry notice](https://www.find-tender.service.gov.uk/Notice/044896-2025)
- **OneAdvanced CMIS:** still in use in the UK. Essex made a direct award to OneAdvanced in 2025 on "single supplier – technical reasons" grounds. Salford ran a £360k tender to replace CMIS (2024). — [Find a Tender](https://www.find-tender.service.gov.uk/Notice/000371-2024)
- **Optime:** listed as a timetabler on the UK G-Cloud marketplace. — [G-Cloud](https://www.applytosupply.digitalmarketplace.service.gov.uk/g-cloud/services/671787672072716)
- **Low-cost / K-12-leaning desktop tools:** aSc Timetables (Slovakia), Lantiv (Timetabling Turbo / Scheduling Studio) and Mimosa (Finland). — [Capterra aSc](https://www.capterra.com/p/10010555/aSc-Timetables/); [Capterra Lantiv](https://www.capterra.com/p/12420/Lantiv-Timetabler/)
- **Open source (background knowledge, unverified in this pass):**
  - UniTime: Apache-licensed, Java. Covers course timetabling, exam timetabling and student sectioning. Originated at Purdue; uses a local-search constraint solver (CPSolver). Used by Purdue and some European universities. — [unitime.org](https://www.unitime.org)
  - FET: GPL, Qt desktop app. Uses a heuristic (recursive swapping) algorithm; widely used by schools and some universities globally. — [lalescu.ro/liviu/fet](https://lalescu.ro/liviu/fet/)

### Inferences
- **North America:** Ad Astra, Coursedog, CollegeNET 25Live and Infosilem dominate, all integrating with Banner, Colleague and Workday. The Ellucian–TimeEdit partnership suggests TimeEdit is pushing into North America.
- **UK/Europe:** TimeEdit, Scientia, Semestry, Celcat and CMIS dominate, and procurements are public. Scientia is the strongest presence in Australia (TechnologyOne).
- **Emerging markets:** aSc, FET and UniTime are the realistic low-cost competitors, which matters for CampusFlow's pricing.

### Gaps
- No 2026 news found for most vendors. "No acquisition found" does not mean none happened.
- Unit4's timetabling status: Unit4 historically resold Scientia, but I did not verify this.

## Features, deployment, pricing

### Takeaway
The enterprise vendors (Ad Astra, Coursedog, Infosilem, 25Live, Scientia, TimeEdit, Celcat, Semestry) all offer SaaS, SIS integration and room optimization, and most offer exam scheduling. None publishes prices. UK tender awards put mid-size university contracts at roughly £360k–£470k over 3–4 years. Desktop tools cost tens to hundreds of dollars.

### Cited Findings
- **UK contract values:**
  - Coventry/TimeEdit: £470,195 ex VAT over 3 years. — [Find a Tender](https://www.find-tender.service.gov.uk/Notice/044896-2025)
  - Salford: £360,000. — [Find a Tender](https://www.find-tender.service.gov.uk/Notice/000371-2024)
  - Westminster: £425,000 (2013, outdated). — [Find a Tender results](https://www.find-tender.service.gov.uk/Notice/000371-2024/PDF)
  - Edinburgh weighted quality 80 / price 20, so buyers prioritize capability over price.
- **Low-cost tools:**
  - Lantiv Timetabling Turbo: from $49/user/month on Capterra (needs checking). — [Capterra](https://www.capterra.com/p/12420/Lantiv-Timetabler/)
  - Mimosa: about $558 single-user licence, per an aggregator. — [SoftwareSuggest](https://www.softwaresuggest.com/mimosa/pricing)
  - aSc: one-time licence tiers, free trial, pay after a satisfactory schedule; amounts are on the vendor price page. — [asctimetables.com](https://asctimetables.com/a/ceny)
- **25Live:** SaaS, covering academic plus event and space scheduling. — [flyer](https://collegenet.com/hubfs/Fliers/25Live%20Flyer%202026-1.pdf)

### Inferences
- CampusFlow's draft → approve → publish workflow, exam room allocation and workload limits are table stakes against the enterprise vendors. Differentiation is more likely to come from price, ease of implementation and emerging-market focus.

### Gaps
- No public US price points found. US board minutes and RFP awards were not searched successfully.
- Per-vendor detail on exam modules, what-if scenarios and faculty preferences was not verified this pass.

## User praise and complaints

### Takeaway
Review volumes are tiny, so the data is anecdotal. The recurring complaints are integration with the SIS and calendars, and implementations falling short of sales promises.

### Cited Findings
- **Coursedog on G2:** too few reviews for insights, averaging 4.8–4.9. Reviewers praise responsive support and how the modules connect. Complaints: failing to integrate with the school schedule or calendars. — [G2](https://g2.com/products/coursedog/reviews)
- **Coursedog on TrustRadius:** 7.8/10 from 2 reviews. A 20k+ student university rated it 6/10, calling it more user friendly but saying implementation "did not go as expected" and sales promises were not met. — [TrustRadius](https://www.trustradius.com/reviews/coursedog-2024-01-30-15-31-45)

### Gaps
- Reddit, EDUCAUSE and Gartner Peer Insights were not searched. There is no review data for Infosilem, Ad Astra, Scientia or TimeEdit.

## Optimization approaches

### Takeaway
Optimization engines are poorly documented outside the open-source projects.

### Cited Findings
- No vendor documentation was found in this pass.

### Inferences
- From background knowledge (unverified): UniTime uses iterative forward search plus local search (CPSolver), and FET uses a heuristic swapping algorithm. Commercial engines are proprietary. CampusFlow could differentiate with an exact MIP/CP solver, for example OR-Tools CP-SAT, but that would need validating.

### Gaps
- Commercial solver approaches (Infosilem, Scientia, TimeEdit, Coursedog) are unconfirmed.
