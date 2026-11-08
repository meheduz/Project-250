# University ERP / SIS Suites and All-in-One Campus Management Systems (as of Dec 2026)

Method note: 11 web searches. Most findings come from search-result summaries of the cited pages, not full-page reads, so check key numbers before publishing. Vendor-supplied figures are marked as such.

## Q1. Enterprise suites: coverage, native vs. partner scheduling/space, market share, recent moves

### Takeaway
The big SIS suites are systems of record for students, courses and sections. Detailed room scheduling, event/space reservation and optimization usually come from partner tools (CollegeNET 25Live/Series25, Accruent EMS, Ad Astra). Equipment inventory, maintenance and faculty workload sit in separate ERP or facilities modules, or nowhere. The market is consolidating: Ellucian absorbed Anthology's SIS/ERP business (closed Dec 31, 2025). Workday is gaining share but its Student rollouts keep slipping, and Oracle has extended PeopleSoft support to 2037.

### Cited Findings
- Market share, North America, by institution count (Jan 2025, text updated Oct 2026): Banner 24%, Colleague 11%, Jenzabar 11%, PeopleSoft 10%, Anthology 10%, Workday 3% and rising — [ListEdTech](https://listedtech.com/blog/north-american-sis-highered-market-share-january-2025-update/)
- A different Q1 2026 global/Tier-1 estimate (Ellucian 21.0%, Oracle 18.5%, Workday 14.2%) uses a different scope and method from ListEdTech, so it conflicts on Workday. Treat it as low reliability (reported via search summary; the source is a market-research aggregator) — see [ListEdTech evolution](https://www.listedtech.com/blog/evolution-sis-market-share/) for the more defensible data
- Gartner published a Magic Quadrant for Higher Education SaaS SIS on 31 Mar 2026. Ellucian says it was named a Leader for the second year in a row — [Gartner abstract](https://www.gartner.com/en/documents/7662761); [Ellucian blog](https://www.ellucian.com/blog/what-gartner-magic-quadrant-saas-student-information-systems-means)
- Ellucian completed its acquisition of Anthology's SIS and ERP business (Anthology Student etc.) on Dec 31, 2025, following Anthology's Chapter 11. It added more than 260 customers and committed to keep supporting the Anthology systems. Encoura took Anthology's engagement/student-success business — [Ellucian newsroom](https://www.ellucian.com/newsroom/ellucian-completes-acquisition-anthologys-sis-and-erp-business); [Campus Technology](https://campustechnology.com/Articles/2026/01/05/Ellucian-Officially-Acquires-Anthologys-SIS-and-ERP-Business.aspx); [ERP Today](https://erp.today/ellucian-completes-anthology-sis-and-erp-acquisition-adding-260-higher-education-customers/)
- At EDUCAUSE 2026, Ellucian showcased "Ellucian Student" plus AI as its end-to-end lifecycle solution — [EDUCAUSE press release](https://www.educause.edu/about/corporate-participation/member-press-releases/educause-2026-ellucian-showcases-ellucian-student-and-higher--educations-ai)
- Banner scheduling in practice: Banner is the system of record for sections and rooms, but campuses commonly pair it with 25Live. Tarleton State reviews its 25Live room inventory after the course data is set in Banner; Appalachian State uses 25Live as its scheduling system — [Tarleton](https://www.tarleton.edu/registrar/academic-classroom-assignments/); [App State](https://registrar.appstate.edu/node/144959)
- Accruent EMS advertises a native, bidirectional integration with Banner covering course, instructor and room data — [Accruent EMS brochure](https://www.accruent.com/hubfs/assets/pdf/brochures/ems-ellucian-the-smarter-way-to-manage-campus-scheduling.pdf)
- CollegeNET 25Live connects to SIS platforms through its LYNX interface. A vendor testimonial claims a "smooth integration with Workday" — [CollegeNET scheduling](https://collegenet.com/scheduling); [CollegeNET preview](https://collegenet.com/preview)
- The scheduling add-on market is moving: JHU (2024), U. Minnesota (June 2025) and Santa Clara (Jan 2026) moved from Ad Astra to 25Live — [JHU Hub](https://hub.jhu.edu/2024/04/03/university-event-scheduling-platform-25live-transition/); [UMN](https://asr.umn.edu/25live); [SCU](https://scu.edu/epo/25live)
- Oracle has reaffirmed that Campus Solutions has no planned end-of-life; rolling support now runs through at least 2037. Oracle is aligning the Campus Solutions UX with Oracle Student (Cloud) for a gradual transition — [Oracle PeopleSoft blog](https://blogs.oracle.com/peoplesoft/peoplesoft-support-extended-through-at-least-2037-long-term-confidence-continued-innovation); [Quest](https://questoraclecommunity.org/learn/blogs/bp4d26-how-oracle-is-evolving-psft-campus-solutions/)
- ERP Today argues that the higher-ed cloud ERP shift "is stuck on the student system" — [ERP Today](https://erp.today/higher-education-erp-cloud-student-system-workday-oracle/)
- SAP Student Lifecycle Management is now offered on S/4HANA Cloud Private Edition. No end-of-support date was found — [SAP](https://www.sap.com/swiss/products/erp/student-lifecycle-management-for-sap-s4hana-cloud-private-edition.html)
- Tribal SITS:Vision is the UK's leading student management system, with an APAC edition. Reported FY2025 revenue was £92.5m and ARR £63.3m, and a first fully SaaS Admissions module launched in the UK in 2026 (both from a third-party profile; unverified) — [Tribal](https://tribalgroup.com/solutions/student-information-systems/sits-vision); [profile](https://yespress.io/tribal-group)
- TechnologyOne Student Management (Australia/NZ/UK) puts AI features in release 26A, backed by ISO 42001 certification. It launched an AI student guide in Feb 2026, and coverage in Oct 2026 described agentic AI across student services built on its APIs — [TechnologyOne](https://www.technology1.com/products/student-management/features); [THE Campus](https://www.timeshighereducation.com/campus/technologyone-launches-ai-guide-simplify-and-personalise-student-access-university-services); [IT Brief](https://itbrief.com.au/story/technologyone-rethinks-ai-enabled-student-services)

### Inferences
- Across the suites, the CampusFlow modules most often left to third parties or spreadsheets are timetable generation/optimization, room and event reservation, exam logistics, equipment inventory, maintenance, and faculty workload. A focused operations layer that integrates with a Banner/Workday/PeopleSoft/SITS system of record has an established precedent in 25Live and EMS.
- Consolidation (Ellucian + Anthology) and long migration runways (PeopleSoft to 2037) mean many institutions will stay on legacy SIS cores for years. Bolt-on operations tools that integrate with them are a realistic wedge.

### Gaps
- Workday Student, Unit4 Student Management and Colleague were not checked at feature level for native scheduling or space capabilities.
- Infosilem's (Ellucian-owned or partner?) status could not be confirmed.
- No 2026 Gartner or Tambellini share figures were available outside paywalls.
- Workday AI and agent announcements for 2026 were not researched.

## Q2. All-in-one and open-source campus systems (emerging markets / smaller institutions)

### Takeaway
A crowded, low-price segment, mostly Indian vendors, sold across South Asia, the Middle East, Africa and Southeast Asia. These are modular ERPs (admissions, fees, attendance, exams, timetable, HR, library, hostel, transport) with published or low prices. Independent evidence on how deep their timetable optimization or facility/maintenance modules go is thin.

### Cited Findings
- OpenEduCat (Odoo-based, open-core): priced per user pack, with cloud or on-prem deployment included. Its own site lists modules from $69/yr, user packs from $299/yr and unlimited users at $4,369/yr. G2 lists an entry price of $444/yr for 25 users — [OpenEduCat pricing](https://openeducat.org/pricing-plan); [OpenEduCat compare page](https://openeducat.org/compare/creatrix-campus/); [G2](https://g2.com/products/openeducat/pricing)
- Fedena: G2 lists the PRO PLUS entry plan at $1,299/yr — [G2 Fedena](https://www.g2.com/products/fedena/pricing)
- Camu (Chennai, founded 2013) serves universities, colleges and schools. It publishes no pricing — [G2 Camu](https://www.g2.com/products/camu-sis/pricing); [G2 comparison](https://www.g2.com/compare/academia-erp-by-serosoft-vs-camu-sis)
- Creatrix Campus: custom enterprise pricing "from $5,000" per institution. This figure comes only from competitor OpenEduCat's page and is unverified — [OpenEduCat compare](https://openeducat.org/compare/creatrix-campus/)
- Academia ERP (Serosoft) reports 200 to 320+ institutions in 32 countries (self-reported, and its brochures conflict). Named customers include Stellenbosch University, Africa University, IIIT Bangalore, KL University and O.P. Jindal Global University. It targets the UAE, Oman, KSA, Kuwait and Qatar — [Academia ERP](https://www.academiaerp.com/); [ME page](https://academiaerp.com/me); [brochure](https://www.academiaerp.com/wp-content/uploads/brochure/AcademiaBrochure.pdf)
- MasterSoft (Nagpur, founded 1995) is an India-focused cloud education ERP vendor with a claimed 2,000+ clients (promotional). No evidence of Middle East or Africa customers was found — [CB Insights](https://www.cbinsights.com/company/mastersoft/); [IndiaMART](https://m.indiamart.com/mastersoft-erp-solutions/aboutus.html)
- Gibbon is free and open source (GPLv3), run by the non-profit Gibbon Foundation. It is K-12-oriented and used by international, public, home and refugee schools; v30 added Calendar and Student Alerts modules — [gibbonedu.org](https://gibbonedu.org/); [GitHub](https://github.com/GibbonEdu/core)

### Inferences
- Price anchors for emerging markets are roughly $300–$5,000 per year for small institutions. A CampusFlow offering for this segment needs comparable price points, or a free self-hosted tier, to compete.
- Gibbon and Fedena lean toward K-12, which leaves university-specific operations (HOD workflows, department workload, section and room optimization) less well served by the open-source options.

### Gaps
- Classe365, Edumarshal and African or Southeast Asian local vendors were not researched. Classe365 pricing was not found.
- Feature depth of timetable auto-generation, maintenance and inventory modules in these products was not verified.

## Q3. Integration standards CampusFlow would need

### Takeaway
For higher education, the key rostering standard is 1EdTech Edu-API, a superset of OneRoster built on the LIS model. It was still at Candidate Final status at last check. OneRoster 1.2 (2022) remains the K-12 and LMS-roster de facto standard, with no 1.3 planned. LTI, SAML/OIDC federation (InCommon/eduGAIN) and iCal sync complete the baseline.

### Cited Findings
- OneRoster 1.2 was finalized in Sept 2022. 1EdTech says higher ed's data model is too complex to reuse OneRoster directly, and no 1.3 is planned — [1EdTech blog](https://1edtech.org/blog/rostering-resources-and-gradebook-standards); [spec](https://imsglobal.org/spec/oneroster/v1p2)
- Edu-API builds on LIS and draws on OneRoster and LTI. Its first release focuses on bulk SIS-to-LMS enrollment exchange. The v1.0 Candidate Final is dated Mar 12, 2025, and no final release notice was found (possibly outdated) — [1EdTech Edu-API](https://www.1edtech.org/Edu-API); [Edu-API PDF](https://www.1edtech.org/sites/default/files/media/docs/2024/Edu-API.pdf); [IMS](https://www.imsglobal.org/node/205881)
- Ed-Fi provides a OneRoster conformance layer (mostly K-12 in the US) — [Ed-Fi docs](https://docs.ed-fi.org/reference/oneroster/)
- Tribal adopted the MCDS higher-learning data standard as a founding partner of MortarCAPS (third-party profile; unverified) — [profile](https://yespress.io/tribal-group)

### Inferences
- Minimum viable integration set: an inbound SIS feed (CSV/REST, Edu-API/OneRoster), SAML 2.0 and OIDC SSO with Shibboleth/InCommon/eduGAIN metadata support, iCal/CalDAV plus Google and Microsoft 365 calendar sync, and an LTI 1.3 launch if CampusFlow surfaces inside an LMS. Vendor-specific APIs (Ellucian Ethos, Workday REST/SOAP, PeopleSoft Integration Broker) will matter more in practice than the standards.

### Gaps
- No sources were gathered this round for SAML/eduGAIN, Ellucian Ethos or the Workday API specifics; the item above is inference from general knowledge.

## Q4. Common complaints about suites (openings for a focused product)

### Takeaway
Workday Student implementations show repeated multi-year delays and nine-figure total project costs. That is strong evidence that suite replacement is slow and costly, which opens room for lightweight operations tools that deliver value without replacing the SIS.

### Cited Findings
- WashU's Workday project cost is approaching $266M, following student protests — [The Register](https://www.theregister.com/2025/12/12/washington_university_workday_costs_revealed/)
- Miami University (Ohio) extended its Workday Student timeline by one year, to 2027, after a reported $14M spend over 2.5 years — [Miami Student](https://www.miamistudent.net/article/2025/10/workday-student-rollout-pushed-back-to-2027); [Miami OH](https://miamioh.edu/workday-info/news-events/2025/09/go-live-update.html)
- Minnesota State postponed Workday Student to a phased start in fall 2028 and full implementation in fall 2029. Separately, a state auditor found payroll issues after its Workday rollout — [Winona State CIO](https://services.winona.edu/TDClient/120/WSUServicePortal/KB/PrintArticle?ID=6046); [The Register](https://www.theregister.com/2026/04/08/minnesota_workday_payroll/)
- University of Maryland delayed Workday in 2023 and now plans a phased rollout from Aug 2027 to Fall 2028 — [UMD Elevate](https://elevate.umd.edu/news-events/elevater-0)
- PeopleSoft customers face "time but not a roadmap" — [ERP Today](https://erp.today/higher-education-erp-cloud-student-system-workday-oracle/)

### Inferences
- The openings are fast time-to-value (weeks, not years), an operations-first UX for faculty, HODs and facility managers, and pricing reachable for institutions in emerging markets.

### Gaps
- G2/Capterra and EDUCAUSE usability complaint data for Banner, Colleague and SITS were not collected. Complaint evidence here is US- and Workday-heavy.
