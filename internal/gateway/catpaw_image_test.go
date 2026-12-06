package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// catpawImageRefusal is catpaw's text-only channel turning an image away.
const catpawImageRefusal = `{"error":{"message":"this provider cannot take images through the text-only conversation"}}`

func TestCapabilityRefusedImageGoesToNextMember(t *testing.T) {
	for _, declared := range []*bool{imageInputBool(false), nil} {
		for _, vision := range []string{"off", ""} {
			for _, tc := range imageTurns("group/g") {
				name := tc.path + "/vision=" + vision
				if declared == nil {
					name += "/undeclared"
				}
				t.Run(name, func(t *testing.T) {
					fresh(t)
					pa, pb := &sightUp{blind: true, saying: catpawImageRefusal}, &sightUp{}
					sa, sb := httptest.NewServer(pa), httptest.NewServer(pb)
					t.Cleanup(sa.Close)
					t.Cleanup(sb.Close)
					const m = "glm"
					for _, x := range []struct {
						id, url string
						in      *bool
					}{{"pa", sa.URL, declared}, {"pb", sb.URL, imageInputBool(true)}} {
						if err := provider.Save(provider.Provider{ID: x.id, Name: x.id, Chat: x.url + "/v1", Key: "k", Models: []string{m}}); err != nil {
							t.Fatal(err)
						}
						if err := catalog.SaveLive(x.id, x.url+"/v1", []catalog.Model{{ID: m, Images: x.in == nil || *x.in, ImageInput: x.in}}); err != nil {
							t.Fatal(err)
						}
					}
					if err := provider.SaveGroup(provider.Group{ID: "g", Name: "G", Members: []string{"pa/" + m, "pb/" + m}, Routing: provider.Ordered}); err != nil {
						t.Fatal(err)
					}
					st := settings.Load()
					st.Vision = vision
					settings.Save(st)
					s := New()
					rec := httptest.NewRecorder()
					s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body)))
					if rec.Code != 200 {
						t.Fatalf("%d %s", rec.Code, rec.Body.String())
					}
					if n := len(pb.sent()); n != 1 {
						t.Fatalf("the member that sees was asked %d times, want 1", n)
					}
				})
			}
		}
	}
}
