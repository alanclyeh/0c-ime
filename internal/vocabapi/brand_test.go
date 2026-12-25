package vocabapi

import (
	"encoding/json"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/0c-biggo/0c-ime/internal/product"
)

// 說明頁、OpenAPI 與 MCP 說明用自家名稱；macOS 上不能把人指到官方版。
func TestTextsUseProductName(t *testing.T) {
	w := httptest.NewRecorder()
	(&Server{}).docs(w, httptest.NewRequest("GET", "/docs", nil))
	spec, err := json.Marshal(OpenAPI("http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	denied := httptest.NewRecorder()
	(&Server{}).data(nil)(denied, httptest.NewRequest("GET", "/v1/status", nil))
	info, err := json.Marshal((&Server{}).rpc(rpcRequest{Method: "initialize"}))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"docs": w.Body.String(), "openapi": string(spec), "401": denied.Body.String(), "initialize": string(info)} {
		if !strings.Contains(text, product.Title) {
			t.Errorf("%s 沒有 %q", name, product.Title)
		}
		if runtime.GOOS == "darwin" && strings.Contains(text, "靈犀") {
			t.Errorf("%s 仍寫靈犀", name)
		}
	}
}
