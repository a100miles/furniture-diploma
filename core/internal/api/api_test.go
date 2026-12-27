package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/a100miles/furniture-diploma/core/internal/arrange"
	"github.com/a100miles/furniture-diploma/core/internal/designer/kb"
	"github.com/a100miles/furniture-diploma/core/internal/designer/planner"
	"github.com/a100miles/furniture-diploma/core/internal/shop"
)

const (
	space   = `"room":{"width":4,"length":3.5,"height":2.7}`
	oldRoom = `"room":{"width":4,"length":3.5,"doors":[{"wall":"front","offset":0.6}]}`
	sofa    = `{"id":"s","category":"sofa","width":2.1,"depth":0.9,"height":0.82}`
	table   = `{"id":"t","category":"coffee_table","width":1.1,"depth":0.6,"height":0.42}`
)

func server(t *testing.T, ai string) http.Handler {
	t.Helper()
	k, err := kb.Default()
	if err != nil {
		t.Fatal(err)
	}
	solver, err := arrange.New()
	if err != nil {
		t.Fatal(err)
	}
	demo, err := shop.Demo()
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Designer: planner.New(k, nil), Solver: solver, Shop: demo, Origins: []string{"http://localhost:5173"}}
	if ai != "" {
		if s.AI, err = url.Parse(ai); err != nil {
			t.Fatal(err)
		}
	}
	return s.Handler()
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func read[T any](t *testing.T, w *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var out T
	if w.Code != status {
		t.Fatalf("got %d %s, want %d", w.Code, w.Body, status)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v in %s", err, w.Body)
	}
	return out
}

func TestRoutes(t *testing.T) {
	h := server(t, "")
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", "/healthz", "", 200, `"products":0`},
		{"GET", "/v1/health", "", 200, `"ready":false`},
		{"POST", "/v1/designs", `{` + space + `,"purpose":"office","budget_kzt":500000}`, 200, `"designs":[]`},
		{"POST", "/v1/designs", `{` + space + `,"purpose":"garage","budget_kzt":500000}`, 422, "garage"},
		{"POST", "/v1/designs", `{"rooms":1}`, 400, "rooms"},
		{"GET", "/v1/designs", "", 405, ""},
		{"POST", "/v1/arrangements", `{` + space + `,"pieces":[]}`, 422, "pieces"},
		{"POST", "/v1/arrangements", `{"room":{"width":0.5,"length":3,"height":2.7},"pieces":[` + sofa + `]}`, 422, "room"},
		{"POST", "/v1/arrangements", `{"room":{"width":4,"length":3,"height":2.7,"doors":[{"wall":"back","offset":3.9,"width":0.9}]},"pieces":[` + sofa + `]}`, 422, "beyond its wall"},
		{"POST", "/v1/arrangements", `{"room":{"width":4,"length":3,"height":2.7,"doors":[{"wall":"roof","offset":2,"width":0.9}]},"pieces":[` + sofa + `]}`, 422, "roof"},
		{"POST", "/v1/arrangements", `{` + space + `,"pieces":[` + sofa + `],"preferences":{"wishes":[{"category":"sofa","location":"moon","relation":"none"}]}}`, 422, "moon"},
		{"POST", "/v1/checks", `{` + space + `,"pieces":[{"id":"a","category":"sofa","width":1,"depth":1,"height":1,"x":1,"z":1,"rotation":45}]}`, 422, "rotation"},
		{"POST", "/v1/recommendations", `{}`, 503, "not running"},
		{"GET", "/v1/unknown", "", 404, ""},
		{"GET", "/api/health", "", 200, `"status":"ok"`},
		{"GET", "/api/catalog/unknown", "", 404, "Item not found"},
		{"GET", "/api/catalog/categories", "", 200, `"wardrobe"`},
		{"GET", "/api/catalog?style=baroque", "", 422, "style"},
		{"GET", "/api/catalog?max_price=-1", "", 422, "max_price"},
		{"POST", "/api/recommendations", `{"room":{"width":50,"length":3},"style":"modern","budget":1000}`, 422, "room"},
		{"POST", "/api/recommendations", `{` + oldRoom + `,"style":"modern","budget":0}`, 422, "budget"},
		{"GET", "/api/projects/missing", "", 404, "Project not found"},
		{"PUT", "/api/projects/missing", `{"name":"a",` + oldRoom + `}`, 404, "Project not found"},
		{"POST", "/api/projects", `{"name":"",` + oldRoom + `}`, 422, "name"},
	} {
		w := call(h, tc.method, tc.path, tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s %s: got %d %s", tc.method, tc.path, tc.body, w.Code, w.Body)
		}
	}
}

func TestArrangementsAndChecks(t *testing.T) {
	h := server(t, "")
	got := read[arrange.Result](t, call(h, "POST", "/v1/arrangements", `{`+space+`,"pieces":[`+table+`,`+sofa+`,
		{"id":"huge","category":"wardrobe","width":3.9,"depth":3.4,"height":2}]}`), 200)
	if len(got.Placements) != 2 || got.Placements[0].ID != "s" || got.Placements[1].ID != "t" || len(got.Unplaced) != 1 {
		t.Fatalf("got %+v", got)
	}
	if rel := got.Placements[1].Relationships; len(rel) != 1 || !strings.HasPrefix(rel[0], "in front of sofa (s)") {
		t.Errorf("relationships %q", rel)
	}
	placed, _ := json.Marshal([]arrange.Placed{got.Placements[0].Placed, got.Placements[1].Placed})
	checked := read[map[string][]string](t, call(h, "POST", "/v1/checks", `{`+space+`,"pieces":`+string(placed)+`}`), 200)
	if len(checked["problems"]) != 0 {
		t.Errorf("problems %q", checked)
	}
	checked = read[map[string][]string](t, call(h, "POST", "/v1/checks", `{`+space+`,"existing":`+string(placed)+`,"pieces":`+string(placed)+`}`), 200)
	if len(checked["problems"]) != 2 {
		t.Errorf("two overlaps expected, got %q", checked)
	}
}

func TestInteriorWallsAreChecked(t *testing.T) {
	h := server(t, "")
	ask := func(walls string) int {
		return call(h, "POST", "/v1/arrangements", `{"room":{"width":5,"length":4,"height":2.7,"walls":[`+walls+`]},"pieces":[`+table+`]}`).Code
	}
	for walls, want := range map[string]int{
		`{"along":"z","at":2.5,"from":0,"to":4,"doors":[{"offset":1,"width":0.8}]}`:   200,
		`{"along":"y","at":2.5,"from":0,"to":4}`:                                      422,
		`{"along":"z","at":2.5,"from":0,"to":4.5}`:                                    422,
		`{"along":"z","at":5.5,"from":0,"to":4}`:                                      422,
		`{"along":"z","at":2.5,"from":3,"to":1}`:                                      422,
		`{"along":"z","at":2.5,"from":0,"to":4,"doors":[{"offset":0.2,"width":0.8}]}`: 422,
	} {
		if got := ask(walls); got != want {
			t.Errorf("%s: got %d, want %d", walls, got, want)
		}
	}
}

type found struct {
	Status     string           `json:"status"`
	Placements []map[string]any `json:"placements"`
	Unplaced   []string         `json:"unplaced"`
}

func TestLayoutNeedsNoModelForPieces(t *testing.T) {
	calls := 0
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(http.StatusTeapot)
		w.Write(body)
	}))
	defer ai.Close()
	h := server(t, ai.URL)
	got := read[found](t, call(h, "POST", "/v1/layout", `{`+space+`,"pieces":[`+table+`,`+sofa+`]}`), 200)
	if calls != 0 || got.Status != "validated_set" || got.Placements[0]["item_id"] != "s" || got.Placements[0]["validation"] != "validated" {
		t.Errorf("calls %d, got %+v", calls, got)
	}
	for _, body := range []string{
		`{` + space + `,"pieces":[` + sofa + `],"instructions":"sofa on the left"}`,
		`{` + space + `,"product_ids":["mebel_kz:1"]}`,
		`{` + space + `,"pieces":[` + sofa + `,` + sofa + `]}`,
		`{` + space + `,"pieces":[{"id":"l","category":"lamp","width":1,"depth":1,"height":1}]}`,
	} {
		calls = 0
		if w := call(h, "POST", "/v1/layout", body); calls != 1 || w.Code != http.StatusTeapot || w.Body.String() != body {
			t.Errorf("%s must reach the AI service unchanged: %d calls, %d %s", body, calls, w.Code, w.Body)
		}
	}
}

func TestForwarding(t *testing.T) {
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			t.Error("the AI service must not see the browser's origin")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/health" {
			io.WriteString(w, `{"ready":true,"model":"qwen","service":"ok"}`)
			return
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]string{"detail": r.Method + " " + r.URL.String()})
	}))
	h := server(t, ai.URL)
	if got := read[map[string]any](t, call(h, "GET", "/v1/health", ""), 200); got["ready"] != true || got["products"] != 0. {
		t.Errorf("health %v", got)
	}
	r := httptest.NewRequest("GET", "/v1/catalog?q=%D0%B4&limit=2", nil)
	r.Header.Set("Origin", "http://localhost:5173")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := read[map[string]string](t, w, 422); got["detail"] != "GET /v1/catalog?q=%D0%B4&limit=2" {
		t.Errorf("forwarded %v", got)
	}
	if v := w.Header().Values("Access-Control-Allow-Origin"); len(v) != 1 || v[0] != "http://localhost:5173" {
		t.Errorf("origins %q", v)
	}
	ai.Close()
	if got := read[map[string]string](t, call(h, "POST", "/v1/apartment", "{}"), 503); got["detail"] != aiDown {
		t.Errorf("detail %v", got)
	}
	if got := read[map[string]any](t, call(h, "GET", "/v1/health", ""), 200); got["ready"] != false {
		t.Errorf("health without the AI service %v", got)
	}
}

func TestCORS(t *testing.T) {
	h := server(t, "")
	for origin, want := range map[string]string{"http://localhost:5173": "http://localhost:5173", "http://evil.test": ""} {
		r := httptest.NewRequest("OPTIONS", "/v1/recommendations", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Access-Control-Request-Method", "POST")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("%s: allowed %q", origin, got)
		}
	}
}

func TestShopRoutes(t *testing.T) {
	h := server(t, "")
	items := read[[]shop.Item](t, call(h, "GET", "/api/catalog?category=sofa&style=modern&max_price=300000", ""), 200)
	if len(items) == 0 {
		t.Error("no modern sofas")
	}
	for _, i := range items {
		if i.Category != "sofa" || i.Price > 300000 {
			t.Errorf("unexpected %+v", i)
		}
	}
	got := read[layoutResponse](t, call(h, "POST", "/api/layout", `{`+oldRoom+`,"item_ids":["nope","coffee-birch","tv-ash","sofa-oslo-3"]}`), 200)
	if len(got.Placements) != 3 || len(got.Violations) != 0 || len(got.Unplaced) != 1 {
		t.Fatalf("layout %+v", got)
	}
	placed, _ := json.Marshal(got.Placements)
	if v := read[[]violation](t, call(h, "POST", "/api/validate", `{`+oldRoom+`,"placements":`+string(placed)+`}`), 200); len(v) != 0 {
		t.Errorf("violations %+v", v)
	}
	bad := `[{"item_id":"sofa-oslo-3","x":0.6,"z":3.2,"rotation":0},{"item_id":"tv-ash","x":0.7,"z":3.2,"rotation":0},{"item_id":"gone","x":1,"z":1}]`
	kinds := map[string]int{}
	for _, v := range read[[]violation](t, call(h, "POST", "/api/validate", `{`+oldRoom+`,"placements":`+bad+`}`), 200) {
		kinds[v.Kind]++
	}
	if kinds["out_of_bounds"] == 0 || kinds["door_blocked"] == 0 || kinds["overlap"] != 1 || kinds["unknown_item"] != 1 {
		t.Errorf("violations %v", kinds)
	}
	w := call(h, "POST", "/api/layout/csv", `{`+oldRoom+`,"item_ids":["nope"]}`)
	if w.Body.String() != "item_id,status,x,z,rotation\nnope,unplaced,,,\n" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") {
		t.Errorf("csv %q", w.Body)
	}
}

// The first prototype turns pieces the other way than /v1: 90 faces +x.
func TestOldRotations(t *testing.T) {
	h := server(t, "")
	got := read[layoutResponse](t, call(h, "POST", "/api/layout", `{"room":{"width":2.1,"length":5},"item_ids":["sofa-oslo-3"]}`), 200)
	if len(got.Placements) != 1 {
		t.Fatalf("got %+v", got)
	}
	p := got.Placements[0]
	facing := map[int]bool{0: p.Z < 1, 180: p.Z > 4, 90: p.X < 1, 270: p.X > 1.1}
	if !facing[p.Rotation] {
		t.Errorf("the sofa faces its wall: %+v", p)
	}
}

func TestProjects(t *testing.T) {
	h := server(t, "")
	body := `{"name":"My living room",` + oldRoom + `,"placements":[{"item_id":"tv-ash","x":2,"z":0.2,"rotation":0}]}`
	made := read[storedProject](t, call(h, "POST", "/api/projects", body), 201)
	loaded := read[storedProject](t, call(h, "GET", "/api/projects/"+made.ID, ""), 200)
	if loaded.Name != "My living room" || loaded.Placements[0].ItemID != "tv-ash" || *loaded.Room.Doors[0].Width != .9 {
		t.Errorf("loaded %+v", loaded)
	}
	read[storedProject](t, call(h, "PUT", "/api/projects/"+made.ID, `{"name":"New",`+oldRoom+`,"style":"loft","budget":5}`), 200)
	loaded = read[storedProject](t, call(h, "GET", "/api/projects/"+made.ID, ""), 200)
	if loaded.Name != "New" || *loaded.Style != "loft" || len(loaded.Placements) != 0 {
		t.Errorf("updated %+v", loaded)
	}
}
