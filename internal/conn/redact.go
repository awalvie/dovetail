package conn

import "regexp"

const mask = "xxxxx"

// kvValue matches a value in a keyword/value string: quoted, or bare.
const kvValue = `(?:'(?:\\.|[^'\\])*'|\S*)`

// kvParam matches " name=value" in a keyword/value string.
func kvParam(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\s*\b` + name + `\s*=\s*` + kvValue)
}

var (
	reKVPassword  = kvParam("password")
	reSSLPassword = kvParam("sslpassword")

	// scheme://user:password@host  (the password may hold "@")
	reUserinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s:/?#@]*):[^\s/?#]*@`)
	// password=..., sslpassword=... in a URL query or a keyword/value string
	reParam = regexp.MustCompile(`(?i)\b((?:ssl)?password)\s*=\s*(?:'(?:\\.|[^'\\])*'|[^\s&#"]*)`)
)

// Redact hides passwords in s. It handles URL userinfo, password and
// sslpassword parameters, and keyword/value strings. s may be a connection
// string or any text that holds one, such as an error message.
func Redact(s string) string {
	s = reUserinfo.ReplaceAllString(s, "${1}:"+mask+"@")
	return reParam.ReplaceAllString(s, "${1}="+mask)
}
