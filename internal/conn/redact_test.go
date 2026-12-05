package conn_test

import (
	"testing"

	"github.com/awalvie/dovetail/internal/conn"
)

func TestRedact(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"url password", "postgres://bob:s3cret@db:5432/app", "postgres://bob:xxxxx@db:5432/app"},
		{"url user only", "postgres://bob@db/app", "postgres://bob@db/app"},
		{"url no userinfo", "postgres://db/app", "postgres://db/app"},
		{"url password with at", "postgres://bob:p@ss@db/app", "postgres://bob:xxxxx@db/app"},
		{"url empty user", "postgres://:pw@db/app", "postgres://:xxxxx@db/app"},
		{"query password", "postgres://db/app?sslmode=disable&password=hunter2&x=1", "postgres://db/app?sslmode=disable&password=xxxxx&x=1"},
		{"query sslpassword", "postgres://db/app?sslpassword=hunter2", "postgres://db/app?sslpassword=xxxxx"},
		{"query first", "postgres://db/app?password=a%26b", "postgres://db/app?password=xxxxx"},
		{"kv", "host=db user=bob password=hunter2 dbname=app", "host=db user=bob password=xxxxx dbname=app"},
		{"kv quoted", "host=db password='a b\\' c' dbname=app", "host=db password=xxxxx dbname=app"},
		{"kv spaces around eq", "host=db password = hunter2 dbname=app", "host=db password=xxxxx dbname=app"},
		{"kv sslpassword", "sslpassword=k host=db", "sslpassword=xxxxx host=db"},
		{"kv upper", "PASSWORD=x", "PASSWORD=xxxxx"},
		{"in error text", `dial "postgres://u:pw@h/d": refused`, `dial "postgres://u:xxxxx@h/d": refused`},
		{"two urls", "a postgres://u:p1@h/d b postgres://v:p2@i/e", "a postgres://u:xxxxx@h/d b postgres://v:xxxxx@i/e"},
		{"plain path", "/tmp/app.db", "/tmp/app.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := conn.Redact(tt.in); got != tt.want {
				t.Errorf("Redact(%q)\n got %q\nwant %q", tt.in, got, tt.want)
			}
		})
	}
}
