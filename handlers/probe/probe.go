package probe

import (
	"net/http"
	"sync"

	"go.laravel.com/web"
)

type Hit struct {
	Via          string `json:"via"`
	HasCookie    bool   `json:"has_cookie"`
	SecFetchSite string `json:"sec_fetch_site"`
	SecFetchDest string `json:"sec_fetch_dest"`
}

var (
	mu   sync.Mutex
	hits []Hit
)

func External(r *web.Request) *web.Response {
	mu.Lock()
	hits = append(hits, Hit{
		Via:          r.URL.Query().Get("via"),
		HasCookie:    r.Header.Get("Cookie") != "",
		SecFetchSite: r.Header.Get("Sec-Fetch-Site"),
		SecFetchDest: r.Header.Get("Sec-Fetch-Dest"),
	})
	mu.Unlock()

	return web.Text("pixel").WithStatus(http.StatusOK)
}

func Hits() []Hit {
	mu.Lock()
	defer mu.Unlock()

	return append([]Hit{}, hits...)
}

func Reset() {
	mu.Lock()
	hits = nil
	mu.Unlock()
}
