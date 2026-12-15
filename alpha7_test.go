package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"fmt"
	"golang.org/x/crypto/argon2"
	"strings"
	"testing"
	"time"
)

func TestArgon2IndependentVector(t *testing.T) {
	got := argon2.IDKey([]byte("test-password"), []byte("0123456789abcdef"), 3, 65536, 4, 32)
	if hex.EncodeToString(got) != "d774d399883c545c11b8dc7253c37ce196dca2c3234964b8dc91f39ef894871c" {
		t.Fatal("Argon2id independent vector mismatch")
	}
}
func TestVaultVersionUpgrade(t *testing.T) {
	p := sample()
	pw := []byte("synthetic-password")
	key := []byte("synthetic-api-key")
	r := Record{Version: 1, KDF: "pbkdf2-hmac-sha256", Rounds: rounds, Salt: bytes.Repeat([]byte{1}, 16), Nonce: bytes.Repeat([]byte{2}, 12)}
	b, _ := aes.NewCipher(derive(pw, r.Salt, rounds))
	g, _ := cipher.NewGCM(b)
	r.Ciphertext = g.Seal(nil, r.Nonce, key, bindingVersion(p, 1))
	plain, e := unseal(p, pw, r)
	if e != nil || !bytes.Equal(plain, key) {
		t.Fatal(e)
	}
	next, e := seal(p, pw, plain)
	if e != nil || next.Version != 2 || next.MemoryKiB != 65536 || next.Parallelism != 4 {
		t.Fatal(e, next)
	}
	plain, e = unseal(p, pw, next)
	if e != nil || !bytes.Equal(plain, key) {
		t.Fatal(e)
	}
	next.MemoryKiB = 1 << 31
	if _, e = unseal(p, pw, next); e == nil {
		t.Fatal("unbounded KDF accepted")
	}
}
func TestRegistryIndependence(t *testing.T) {
	for _, q := range providers() {
		p, _ := preset(q.ID)
		if q.Endpoint != "" || q.Auth == "native" {
			if presetIdentity(p) != q.ID {
				t.Fatal(q.ID)
			}
		}
		p.Model = "unrelated"
		p.Source = "https://invalid.example"
		if q.Endpoint != "" || q.Auth == "native" {
			if presetIdentity(p) != q.ID {
				t.Fatal("mutable model changed access identity")
			}
		}
	}
	for _, k := range []string{"\"model\"", "\"roles\"", "\"context\"", "\"compact\"", "\"retirement\""} {
		if bytes.Contains(registryJSON, []byte(k)) {
			t.Fatal("model metadata in provider registry", k)
		}
	}
	for _, b := range [][]byte{modelPolicyJSON, modelCatalogJSON, lifecycleRegistryJSON} {
		for _, k := range []string{"\"endpoint\"", "\"auth\"", "\"secret\""} {
			if bytes.Contains(b, []byte(k)) {
				t.Fatal("access settings in model registry", k)
			}
		}
	}
	seen := map[string]lifeSource{}
	for id, ss := range lifecycleRegistry() {
		if _, ok := preset(id); !ok {
			t.Fatal("unknown preset", id)
		}
		for _, s := range ss {
			if validID(s.ID) != nil || !strings.HasPrefix(s.URL, "https://") {
				t.Fatal(s)
			}
			if x, ok := seen[s.ID]; ok && x != s {
				t.Fatal("source id reused", s)
			}
			seen[s.ID] = s
		}
	}
}
func TestNewProviderParsers(t *testing.T) {
	fixtures := []struct {
		k, body, id string
		count       int
		ctx         int
	}{
		{"glm-plan", "## Supported Models\n- All plans support GLM-5.4, GLM-5.3, GLM-5.3-Flash\n## Other\nGLM-4.5", "glm-5.4", 3, 0},
		{"glm-plan", "## 可用模型\n- 所有套餐均支持 GLM-5.4、GLM-5.3、GLM-5.3-Flash\n## 历史模型\nGLM-4.5", "glm-5.3-flash", 3, 0},
		{"glm-featured", "## Featured Models\n| Model | Type | Context | Output |\n| glm-5.4 | text | 1M | 128K |\n| GLM-4.5 legacy | text | 128K | 32K |", "glm-5.4", 1, 1024},
		{"minimax-api", "## Language\n| Model | Context |\n| MiniMax-M4 | 1M |\n> | MiniMax-M3 | 128K |\n## Speech\n| MiniMax-M2 | 32K |", "MiniMax-M4", 1, 1024},
		{"minimax-plan", "## Configure MiniMax API\n{\"ANTHROPIC_BASE_URL\":\"https://example.com\",\"ANTHROPIC_MODEL\":\"MiniMax-M4[1m]\"}\n## Other\n\"ANTHROPIC_MODEL\":\"MiniMax-M3\"", "MiniMax-M4", 1, 0},
		{"mimo-api", "<table><tr><th>模型 ID</th><th>能力支持</th><th>长度限制</th></tr><tr><td>mimo-v2.6-pro</td><td>文本生成 工具调用</td><td>上下文窗口：1M 最大输出：128K</td></tr><tr><td>mimo-v2.6-tts</td><td>语音</td><td>32K</td></tr></table>", "mimo-v2.6-pro", 1, 1024},
		{"mimo-token", "<p>Token Plan 支持哪些模型？ mimo-v2.6-pro mimo-v2.6-flash mimo-v2.6-ultraspeed</p><p>套餐多少钱？mimo-v1</p>", "mimo-v2.6-ultraspeed", 3, 0},
		{"mimo-retirement", "<table><tr><th>下线模型</th><th>下线时间</th><th>说明</th><th>系统替换模型</th></tr><tr><td>mimo-v2.5-pro</td><td>2026.10.21 20:00（UTC+8）</td><td>text</td><td>mimo-v2.6-pro</td></tr></table>", "mimo-v2.5-pro", 1, 0},
	}
	for _, f := range fixtures {
		t.Run(f.k+f.id, func(t *testing.T) {
			m, _, e := parseLife(lifeSource{Kind: f.k}, []byte(f.body))
			if e != nil || len(m) != f.count || m[f.id].ID != f.id || m[f.id].ContextK != f.ctx {
				t.Fatal(m, e)
			}
			if _, _, e = parseLife(lifeSource{Kind: f.k}, []byte("<p>temporary error page</p>")); e == nil {
				t.Fatal("unscoped error page accepted")
			}
		})
	}
}
func TestPositiveEvidenceNotRemoval(t *testing.T) {
	s := lifeSource{Kind: "minimax-plan"}
	now := time.Now()
	a, _, _ := lifeAdvance(s, lifeState{}, map[string]lifeModel{"MiniMax-M4": {ID: "MiniMax-M4"}}, "a", now)
	a, e, err := lifeAdvance(s, a, map[string]lifeModel{"MiniMax-M5": {ID: "MiniMax-M5"}}, "b", now.Add(time.Hour))
	if err != nil || len(e) != 1 || e[0].Kind != "newly-observed" || len(a.Models) != 2 || len(a.Missing) > 0 {
		t.Fatal(a, e, err)
	}
}
func TestStagedReminders(t *testing.T) {
	end := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	v := lifeState{Models: map[string]lifeModel{"old": {ID: "old", Retirement: end.Unix(), Replacement: "new"}}}
	for _, d := range []int{31, 30, 29, 14, 13, 7, 2, 1, 0} {
		var ev []lifeEvent
		v, ev = lifeReminders(v, end.Add(-time.Duration(d)*24*time.Hour))
		want := ""
		switch d {
		case 30, 14, 7, 1:
			want = fmt.Sprintf("retirement-within-%dd", d)
		case 0:
			want = "retirement-date-reached"
		}
		if want == "" && len(ev) > 0 || want != "" && (len(ev) != 1 || ev[0].Kind != want) {
			t.Fatal(d, ev)
		}
	}
	_, ev := lifeReminders(v, end.Add(time.Hour))
	if len(ev) != 0 {
		t.Fatal("duplicate reached", ev)
	}
}
func TestOfflineReminder(t *testing.T) {
	a := App{Root: t.TempDir()}
	s := lifeSource{ID: "offline", Kind: "retirement"}
	now := time.Now()
	v := lifeState{Checked: now.Unix(), Success: now.Unix(), Models: map[string]lifeModel{"old": {ID: "old", Retirement: now.Add(24 * time.Hour).Unix()}}}
	if e := writeJSON(a.Root+"/lifecycle-offline.json", v); e != nil {
		t.Fatal(e)
	}
	f := func(lifeSource) ([]byte, error) { return nil, errors.New("offline") }
	_, ev, e := a.lifeCheck(s, true, now, f)
	if e == nil || len(ev) != 1 || ev[0].Kind != "retirement-within-1d" {
		t.Fatal(ev, e)
	}
	_, ev, _ = a.lifeCheck(s, true, now.Add(25*time.Hour), f)
	if len(ev) != 1 || ev[0].Kind != "retirement-date-reached" {
		t.Fatal(ev)
	}
}

func TestArkAgentCatalog(t *testing.T) {
	b := lifeFixture(`<tr><th>分类</th><th>领域</th><th>模型名称</th><th>长度限制(token)</th><th>输入模态</th><th>Small</th><th>Medium</th><th>Large</th><th>Max</th></tr><tr><td>模型</td><td>文本生成（标准）</td><td>glm-5.4</td><td>上下文窗口：1024K 最大输出：128K</td><td>文本</td><td>◉</td><td>◉</td><td>◉</td><td>◉</td></tr><tr><td>图像生成</td><td>image-model</td><td>上下文窗口：256K</td><td>图像</td><td>◉</td><td>◉</td><td>◉</td><td>◉</td></tr>`)
	m, _, e := parseLife(lifeSource{Kind: "ark-agent"}, b)
	if e != nil || len(m) != 1 || m["glm-5.4"].ContextK != 1024 {
		t.Fatal(m, e)
	}
}
