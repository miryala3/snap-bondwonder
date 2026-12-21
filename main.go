package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

//go:embed ui.html
var uiFS embed.FS

// Set at compile time via -ldflags "-X main.defaultApp=warnor"
var defaultApp = "warnor"
var appVersion = "1.3.0"

type AppMeta struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Subtitle string `json:"subtitle"`
	Topic    string `json:"topic"`
	Accent   string `json:"accent"`
	WebURL   string `json:"webUrl"`
	Items    []Item `json:"items"`
}

type Item struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Detail   string `json:"detail"`
	Metric   string `json:"metric"`
	Badge    string `json:"badge"`
	URL      string `json:"url,omitempty"`
}

var suiteCatalog = map[string]AppMeta{
	"warnor": {
		ID: "warnor", Name: "Warnor TV", Subtitle: "Live Earth, Space, Museum & Public-Domain Broadcasts",
		Topic: "space", Accent: "#38bdf8", WebURL: "https://linus-pro.com/aerial/",
		Items: []Item{
			{ID: "w1", Category: "Live Satellites & Earth", Title: "ISS Live Earth View (HDEV)", Subtitle: "Low Earth Orbit · 408 km · 27,600 km/h", Detail: "Continuous external HD Earth observation from the International Space Station with live telemetry and G-Only Lock.", Metric: "LIVE 4K", Badge: "ORBIT", URL: "https://linus-pro.com/aerial/"},
			{ID: "w2", Category: "Live Satellites & Earth", Title: "GOES-East Full Disk Weather", Subtitle: "NOAA Geostationary · Western Hemisphere", Detail: "Real-time GeoColor satellite imagery of North & South America and Atlantic storm corridors from NOAA NESDIS.", Metric: "10m SYNC", Badge: "NOAA", URL: "https://cdn.star.nesdis.noaa.gov/GOES16/ABI/FD/GEOCOLOR/1808x1808.jpg"},
			{ID: "w3", Category: "Free Live TV & World", Title: "NASA+ Science & Mission Control", Subtitle: "Houston · Kennedy · JPL Live", Detail: "Official public-domain NASA spaceflight briefings, planetary science documentaries, and Artemis coverage.", Metric: "24/7", Badge: "NASA+", URL: "https://plus.nasa.gov/"},
			{ID: "w4", Category: "Public Domain Films", Title: "Classic Cinema & 1920s–1960s Archives", Subtitle: "Restored Public Domain Feature Reels", Detail: "Curated G-rated classic films, historic newsreels, and vintage science reels preserved in the public domain.", Metric: "42 CH", Badge: "CLASSIC", URL: "https://linus-pro.com/aerial/"},
			{ID: "w5", Category: "Museums & Cams", Title: "Monterey Bay Kelp Forest & Jelly Cam", Subtitle: "Monterey, California · Live Marine Exhibit", Detail: "Calming live underwater views of Pacific kelp forest ecosystems and deep-sea jellies.", Metric: "LIVE CAM", Badge: "MUSEUM", URL: "https://www.montereybayaquarium.org/animals/live-cams"},
			{ID: "w6", Category: "Space & Science", Title: "JWST Deep Field & Carina Nebula", Subtitle: "James Webb Space Telescope · STScI", Detail: "Infrared deep-space imagery showing star-forming nurseries and early-universe galaxies.", Metric: "JWST", Badge: "DEEP SPACE", URL: "https://webbtelescope.org/"},
		},
	},
	"caregraph": {
		ID: "caregraph", Name: "CareGraph Clinical", Subtitle: "Clinical Intelligence, Triage & Evidence Briefs",
		Topic: "clinical", Accent: "#14b8a6", WebURL: "https://caregraph.net/",
		Items: []Item{
			{ID: "cg1", Category: "Triage & Protocols", Title: "Chest Pain Rapid Risk Stratification", Subtitle: "HEART Score · Troponin Delta · ECG Checklist", Detail: "Structured bedside decision aid covering history, ECG findings, age, risk factors, and serial troponin kinetics. Offline-first with zero patient PII.", Metric: "HEART 0–10", Badge: "CARDIAC"},
			{ID: "cg2", Category: "Triage & Protocols", Title: "Sepsis-3 & qSOFA Screening", Subtitle: "RR >=22 · Altered Mentation · SBP <=100", Detail: "Rapid bedside screening workflow with 1-hour bundle reminders (lactate, blood cultures, crystalloid resuscitation).", Metric: "1-HR BUNDLE", Badge: "CRITICAL"},
			{ID: "cg3", Category: "Medications", Title: "Renal Dosing & CrCl Calculator", Subtitle: "Cockcroft-Gault & CKD-EPI Reference", Detail: "Instant bedside renal adjustment guide for common inpatient antibiotics, anticoagulants, and analgesics.", Metric: "eGFR / CrCl", Badge: "PHARM"},
			{ID: "cg4", Category: "Clinical Briefs", Title: "Anticoagulation Reversal Quick-Card", Subtitle: "Warfarin · Apixaban · Rivaroxaban · Dabigatran", Detail: "Evidence-based reversal pathways for life-threatening bleeding and urgent procedural preparation.", Metric: "PROTOCOL", Badge: "HEME"},
		},
	},
	"linuspro": {
		ID: "linuspro", Name: "LINUS Pro Academy", Subtitle: "Interactive STEM, Quantum & Career Academy",
		Topic: "stem", Accent: "#8b5cf6", WebURL: "https://linus-pro.com/",
		Items: []Item{
			{ID: "lp1", Category: "Quantum & Physics", Title: "Qubit Superposition & Gate Lab", Subtitle: "3-Level Classroom Challenge · Hadamard & CNOT", Detail: "Explore Bloch sphere states, entanglement pairs, and quantum error intuition through interactive 3-tier puzzles.", Metric: "LEVEL 1–3", Badge: "QUANTUM"},
			{ID: "lp2", Category: "Systems & Logic", Title: "L8 Mesh Routing & Consensus", Subtitle: "Up to 100-Player Local / Offline Classroom Sync", Detail: "Master packet resilience, Byzantine fault intuition, and low-latency routing in a G-rated classroom simulation.", Metric: "100 USERS", Badge: "NETWORK"},
			{ID: "lp3", Category: "Orbital Mechanics", Title: "Hohmann Transfer & Delta-V Planner", Subtitle: "LEO to Lunar & Martian Orbits", Detail: "Compute transfer windows, periapsis burns, and orbital velocity budgets with instant visual feedback.", Metric: "STEM LAB", Badge: "ASTRO"},
			{ID: "lp4", Category: "Economics & Civics", Title: "S&P 500 Sector & Capital Simulator", Subtitle: "11 GICS Sectors · Civic Grant Literacy", Detail: "Understand how real companies, municipal bonds, and public workforce grants create sustainable careers.", Metric: "11 SECTORS", Badge: "CAREERS"},
		},
	},
	"kinnova": {
		ID: "kinnova", Name: "KinNova Family Care", Subtitle: "Family Eldercare Circles, Meds & Safety Radar",
		Topic: "eldercare", Accent: "#f59e0b", WebURL: "https://kinnova.org/",
		Items: []Item{
			{ID: "kn1", Category: "Daily Care Circle", Title: "Morning & Evening Medication Schedule", Subtitle: "Refill Countdowns · On-Device Encrypted Notes", Detail: "Track prescriptions, dosages, and pharmacy refill dates locally on your device — zero cloud health profiling.", Metric: "100% LOCAL", Badge: "MEDS"},
			{ID: "kn2", Category: "Emergency & ICE", Title: "One-Tap ICE & Allergy Card", Subtitle: "Primary Doctor · Pharmacy · Emergency Contacts", Detail: "Instant summary of allergies, blood type, medications, and family care circle numbers.", Metric: "ICE READY", Badge: "SAFETY"},
			{ID: "kn3", Category: "Home Safety", Title: "8-Point Senior Fall Prevention Audit", Subtitle: "Lighting · Grab Bars · Rugs · Footwear", Detail: "Interactive room-by-room home safety checklist designed with occupational therapy fall-reduction principles.", Metric: "8 CHECKS", Badge: "AUDIT"},
			{ID: "kn4", Category: "Vitals & Visits", Title: "Blood Pressure & Weight Trend Log", Subtitle: "7-Day & 30-Day Doctor Visit Packet", Detail: "Log home BP, pulse, and glucose readings and export a crisp summary for upcoming geriatrician appointments.", Metric: "EXPORT", Badge: "VITALS"},
		},
	},
	"linustimes": {
		ID: "linustimes", Name: "Linus Times", Subtitle: "Independent Science, Tech & Global Dispatch",
		Topic: "news", Accent: "#ef4444", WebURL: "https://linustimes.com/",
		Items: []Item{
			{ID: "lt1", Category: "Science & Space", Title: "Orbital Observations & Next-Gen Telemetry", Subtitle: "Independent Science Desk · Primary Sources", Detail: "Concise, signal-rich dispatches on orbital infrastructure, Earth observation satellites, and open science datasets.", Metric: "BRIEF", Badge: "SCIENCE"},
			{ID: "lt2", Category: "Computing & AI", Title: "Local-First Inference on Consumer Silicon", Subtitle: "Edge Clusters · Open Weights · Privacy", Detail: "How hybrid Apple Silicon and ARM cloud nodes deliver fast inference without harvesting user data.", Metric: "DEEP DIVE", Badge: "TECH"},
			{ID: "lt3", Category: "Health & Longevity", Title: "Preventive Geriatrics & Home Care Tech", Subtitle: "Clinical & Family Care Reporting", Detail: "Evidence-based coverage of senior fall prevention, medication adherence, and caregiver support tools.", Metric: "HEALTH", Badge: "CLINICAL"},
		},
	},
	"trajectway": {
		ID: "trajectway", Name: "Trajectway", Subtitle: "S&P 500 Careers, Pay Curves & Training Grants",
		Topic: "careers", Accent: "#22c55e", WebURL: "https://trajectway.com/",
		Items: []Item{
			{ID: "tw1", Category: "S&P 500 Sectors", Title: "Information Technology & Semiconductors", Subtitle: "5-Year Pay Curve: $88k -> $195k", Detail: "Visual career ladders across embedded firmware, cloud infrastructure, and silicon verification.", Metric: "$142k MED", Badge: "TECH"},
			{ID: "tw2", Category: "S&P 500 Sectors", Title: "Health Care & Clinical Informatics", Subtitle: "5-Year Pay Curve: $72k -> $158k", Detail: "Explore nursing informatics, clinical data engineering, and allied health tracks with clear licensing milestones.", Metric: "$118k MED", Badge: "HEALTH"},
			{ID: "tw3", Category: "Government Grants", Title: "Federal WIOA & Pell Workforce Funding", Subtitle: "Tuition & Retraining Grants", Detail: "Step-by-step eligibility checklist for federal, state, and local retraining grants plus SBA microloans.", Metric: "GRANTS", Badge: "FUNDING"},
		},
	},
	"cludu": {
		ID: "cludu", Name: "Cludu Search", Subtitle: "Zero-Tracking Research & Knowledge Discovery",
		Topic: "research", Accent: "#3b82f6", WebURL: "https://linussoftware.com/",
		Items: []Item{
			{ID: "cl1", Category: "Primary Literature", Title: "OpenAlex & PubMed Research Navigator", Subtitle: "Zero-Tracking Query Builder · Direct Citations", Detail: "Compose structured scholarly queries across 250M+ open papers with zero search history profiling.", Metric: "250M+ DOCS", Badge: "SCHOLAR"},
			{ID: "cl2", Category: "Public Datasets", Title: "NASA, NOAA & Census Open Data Index", Subtitle: "Verified Government & Scientific Portals", Detail: "Direct jump links to authoritative Earth science, climate, demographic, and macroeconomic APIs.", Metric: "OPEN DATA", Badge: "DATASETS"},
			{ID: "cl3", Category: "Engineering Docs", Title: "RFCs, W3C Specs & Systems References", Subtitle: "Fast Offline-Cached Technical Lookup", Detail: "Distraction-free lookup for networking standards, security specifications, and developer documentation.", Metric: "ZERO ADS", Badge: "SPECS"},
		},
	},
	"acliva": {
		ID: "acliva", Name: "Acliva", Subtitle: "Preventive Care & Outpatient Health Intelligence",
		Topic: "clinical", Accent: "#0ea5e9", WebURL: "https://acliva.com/",
		Items: []Item{
			{ID: "ac1", Category: "Preventive Care", Title: "Annual Screening & Immunization Schedule", Subtitle: "USPSTF Evidence-Based Reference", Detail: "Age-stratified preventive health milestones kept 100% on-device with zero patient data collection.", Metric: "USPSTF", Badge: "PREVENT"},
			{ID: "ac2", Category: "Outpatient Prep", Title: "Specialist Visit Question Builder", Subtitle: "Structured Labs, Symptoms & Meds Checklist", Detail: "Prepare clear, prioritized clinical questions before primary care or specialist visits.", Metric: "OFFLINE", Badge: "VISIT"},
		},
	},
	"bizcore": {
		ID: "bizcore", Name: "BizCore", Subtitle: "Small Business Operations, Cashflow & Unit Economics",
		Topic: "careers", Accent: "#6366f1", WebURL: "https://bizcore.one/",
		Items: []Item{
			{ID: "bc1", Category: "Unit Economics", Title: "Gross Margin & Runway Calculator", Subtitle: "CAC, LTV & Break-Even Reference", Detail: "Transparent small-business operating ratios and monthly cashflow hygiene checklists.", Metric: "FINANCE", Badge: "OPS"},
			{ID: "bc2", Category: "Compliance", Title: "LLC Annual Filing & Tax Calendar", Subtitle: "Quarterly Estimates · State Renewals", Detail: "Keep state registrations, EIN records, and vendor compliance milestones organized locally.", Metric: "CALENDAR", Badge: "LLC"},
		},
	},
	"bondwonder": {
		ID: "bondwonder", Name: "BondWonder", Subtitle: "Treasury, Municipal & Fixed-Income Yield Explorer",
		Topic: "careers", Accent: "#059669", WebURL: "https://bondwonder.com/",
		Items: []Item{
			{ID: "bw1", Category: "US Treasuries", Title: "T-Bill, T-Note & TIPS Yield Ladder", Subtitle: "4-Week to 30-Year Maturity Reference", Detail: "Understand yield-to-maturity, duration risk, and state-tax-exempt Treasury ladders.", Metric: "TREASURY", Badge: "RATES"},
			{ID: "bw2", Category: "Municipal Bonds", Title: "Tax-Equivalent Yield (TEY) Guide", Subtitle: "Federal & State Tax Bracket Comparison", Detail: "Compare general-obligation and revenue municipal bonds transparently with zero tracking.", Metric: "MUNI", Badge: "INCOME"},
		},
	},
	"greatplanet": {
		ID: "greatplanet", Name: "Greatplanet", Subtitle: "Earth Conservation, Climate & National Parks",
		Topic: "space", Accent: "#22c55e", WebURL: "https://linussoftware.com/",
		Items: []Item{
			{ID: "gp1", Category: "Earth Observation", Title: "Global Biomes & Protected Watersheds", Subtitle: "NASA & NOAA Public-Domain Earth Atlas", Detail: "Explore national parks, coral reef telemetry, and reforestation corridors.", Metric: "ATLAS", Badge: "EARTH"},
			{ID: "gp2", Category: "Conservation", Title: "Clean Energy & Grid Carbon Tracker", Subtitle: "Public Grid Mix & Solar Insolation", Detail: "Educational guide to renewable capacity, hydropower storage, and urban tree canopies.", Metric: "CLIMATE", Badge: "GREEN"},
		},
	},
	"linusai": {
		ID: "linusai", Name: "LINUS AI", Subtitle: "Local-First Open-Weights AI & Prompt Workbench",
		Topic: "research", Accent: "#a855f7", WebURL: "https://ownllm.org/",
		Items: []Item{
			{ID: "la1", Category: "Local Inference", Title: "Apple Silicon & Edge Cluster Sizing", Subtitle: "GGUF / MLX Memory & Token Throughput", Detail: "Plan private local LLM deployments across Mac Studio, MacBook Pro, and ARM cloud nodes.", Metric: "LOCAL AI", Badge: "MLX"},
			{ID: "la2", Category: "Prompt Lab", Title: "Structured Reasoning & Verification Templates", Subtitle: "Code Audit · Literature Review · Extraction", Detail: "Offline library of high-precision prompt frameworks for engineering and research workflows.", Metric: "OFFLINE", Badge: "PROMPTS"},
		},
	},
	"estate": {
		ID: "estate", Name: "LINUS Estate", Subtitle: "Private Family Estate & Legacy Document Vault",
		Topic: "eldercare", Accent: "#d97706", WebURL: "https://linussoftware.com/",
		Items: []Item{
			{ID: "es1", Category: "Family Vault", Title: "Essential Household Document Checklist", Subtitle: "Deeds · Policies · Directives · Contacts", Detail: "Organize where physical deeds, insurance policies, and healthcare proxies are stored — 100% private on-device.", Metric: "PRIVATE", Badge: "VAULT"},
			{ID: "es2", Category: "Continuity", Title: "Trusted Executor & Emergency Binder", Subtitle: "Step-by-Step Family Readiness Guide", Detail: "Plain-language checklist to help families locate key accounts, advisors, and instructions safely.", Metric: "OFFLINE", Badge: "LEGACY"},
		},
	},
	"osprey": {
		ID: "osprey", Name: "Osprey by LINUS", Subtitle: "Aerial Telemetry, Aviation Weather & Flight Radar",
		Topic: "space", Accent: "#0d9488", WebURL: "https://linus-pro.com/aerial/",
		Items: []Item{
			{ID: "os1", Category: "Aviation Weather", Title: "METAR / TAF Decoder & Density Altitude", Subtitle: "NOAA Aviation Weather Reference", Detail: "Quick offline reference for standard METAR abbreviations, crosswind components, and VFR minimums.", Metric: "METAR", Badge: "FLIGHT", URL: "https://aviationweather.gov/"},
			{ID: "os2", Category: "Aerial Telemetry", Title: "Orbital & High-Altitude Horizon Calculator", Subtitle: "Line-of-Sight Radio & Optical Range", Detail: "Compute horizon distance, elevation angles, and satellite pass windows without location tracking.", Metric: "TELEMETRY", Badge: "AERIAL"},
			{ID: "os3", Category: "Preflight Check", Title: "PAVE & IMSAFE Human-Factors Checklist", Subtitle: "Pilot · Aircraft · enVironment · External Pressures", Detail: "Structured general-aviation risk-assessment briefing card kept 100% offline with zero GPS tracking.", Metric: "BRIEFING", Badge: "SAFETY"},
		},
	},
}

func main() {
	appFlag := flag.String("app", defaultApp, "App ID (warnor, caregraph, linuspro, kinnova, linustimes, trajectway, cludu)")
	headless := flag.Bool("headless", false, "Serve without opening a desktop window (for CI/health checks)")
	flag.Parse()

	meta, ok := suiteCatalog[*appFlag]
	if !ok {
		meta = suiteCatalog["warnor"]
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen failed: %v\n", err)
		os.Exit(1)
	}
	addr := "http://" + ln.Addr().String()

	mux := http.NewServeMux()
	registerSoftBioRoutes(mux)
	registerMFARoutes(mux)
	registerAdaptiveAuthRoutes(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		data, _ := uiFS.ReadFile("ui.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/api/app", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"app":      meta,
			"version":  appVersion,
			"platform": runtime.GOOS + "/" + runtime.GOARCH,
			"allApps":  suiteCatalog,
		})
	})
	mux.HandleFunc("/api/sponsor", func(w http.ResponseWriter, r *http.Request) {
		topic := r.URL.Query().Get("topic")
		if topic == "" {
			topic = meta.Topic
		}
		w.Header().Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 4 * time.Second}
		endpoints := []string{
			"https://linus-pro.com/world/api/suite/sponsors?topic=" + topic,
			"https://linussoftware.com/assets/sponsors-" + topic + ".json",
			"https://mirla.pro/api/sponsors?topic=" + topic,
		}
		for _, ep := range endpoints {
			resp, err := client.Get(ep)
			if err != nil || resp.StatusCode != 200 {
				if resp != nil {
					resp.Body.Close()
				}
				continue
			}
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			var env struct {
				Topic    string `json:"topic"`
				Sponsors []struct {
					Label    string `json:"label"`
					Badge    string `json:"badge"`
					Sponsor  string `json:"sponsor"`
					Headline string `json:"headline"`
					URL      string `json:"url"`
				} `json:"sponsors"`
				Sponsor  string `json:"sponsor"`
				Headline string `json:"headline"`
				URL      string `json:"url"`
				Badge    string `json:"badge"`
			}
			if json.Unmarshal(raw, &env) == nil {
				if len(env.Sponsors) > 0 {
					s := env.Sponsors[0]
					b := s.Label
					if b == "" {
						b = s.Badge
					}
					if b == "" {
						b = "SPONSORED · ZERO TRACKING"
					}
					u := s.URL
					if u == "" {
						u = "https://linussoftware.com/"
					}
					_ = json.NewEncoder(w).Encode(map[string]string{
						"topic": topic, "sponsor": s.Sponsor, "headline": s.Headline, "url": u, "badge": b,
					})
					return
				}
				if env.Sponsor != "" {
					_ = json.NewEncoder(w).Encode(map[string]string{
						"topic": topic, "sponsor": env.Sponsor, "headline": env.Headline, "url": env.URL, "badge": env.Badge,
					})
					return
				}
			}
		}
		_, _ = w.Write([]byte(`{"topic":"` + topic + `","sponsor":"LINUS Software LLC","headline":"100% Ad-Supported via Zero-Tracking Contextual Sponsorships · G-Rated","url":"https://linussoftware.com/","badge":"SPONSORED · ZERO TRACKING"}`))
	})

	srv := &http.Server{Handler: mux}
	if !*headless {
		go func() {
			time.Sleep(150 * time.Millisecond)
			openDesktopWindow(addr)
		}()
	}
	fmt.Printf("%s v%s (%s/%s) running at %s\n", meta.Name, appVersion, runtime.GOOS, runtime.GOARCH, addr)
	if err := srv.Serve(ln); err != nil && !strings.Contains(err.Error(), "closed") {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}

func openDesktopWindow(url string) {
	switch runtime.GOOS {
	case "windows":
		// Launch as a clean native frameless Edge/Chrome app window on Windows 10/11
		for _, bin := range []string{"msedge", "chrome"} {
			if p, err := exec.LookPath(bin); err == nil {
				_ = exec.Command(p, "--app="+url, "--window-size=1220,800").Start()
				return
			}
		}
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "linux":
		for _, bin := range []string{"chromium", "chromium-browser", "google-chrome", "brave-browser"} {
			if p, err := exec.LookPath(bin); err == nil {
				_ = exec.Command(p, "--app="+url, "--window-size=1220,800").Start()
				return
			}
		}
		_ = exec.Command("xdg-open", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	}
}
