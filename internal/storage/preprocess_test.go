package storage

import "testing"

func TestPreprocess(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "xml declaration stripped",
			in:   `<?xml version="1.0" encoding="UTF-8"?><p>hello</p>`,
			want: `<p>hello</p>`,
		},
		{
			name: "xml declaration stripped case insensitive",
			in:   `<?XML version="1.0"?><p>hi</p>`,
			want: `<p>hi</p>`,
		},
		{
			name: "cdata unwrapped and escaped",
			in:   `<p><![CDATA[if x < y && y > z]]></p>`,
			want: `<p>if x &lt; y &amp;&amp; y > z</p>`,
		},
		{
			name: "cdata with only ampersand is escaped",
			in:   `<p><![CDATA[AT&T]]></p>`,
			want: `<p>AT&amp;T</p>`,
		},
		{
			name: "cdata with only less-than is escaped",
			in:   `<p><![CDATA[a<b]]></p>`,
			want: `<p>a&lt;b</p>`,
		},
		{
			name: "empty cdata block",
			in:   `<p><![CDATA[]]></p>`,
			want: `<p></p>`,
		},
		{
			name: "multiple cdata blocks all unwrapped",
			in:   `<a><![CDATA[1<2]]></a><b><![CDATA[x&y]]></b><c><![CDATA[ok]]></c><d><![CDATA[<tag>]]></d>`,
			want: `<a>1&lt;2</a><b>x&amp;y</b><c>ok</c><d>&lt;tag></d>`,
		},
		{
			name: "xml decl and cdata combined",
			in:   `<?xml version="1.0"?><root><![CDATA[a<b&c]]></root>`,
			want: `<root>a&lt;b&amp;c</root>`,
		},
		{
			name: "cdata spanning multiple lines",
			in:   "<p><![CDATA[line1\nline2 & <x>]]></p>",
			want: "<p>line1\nline2 &amp; &lt;x></p>",
		},
		{
			name: "no-op plain xhtml",
			in:   `<p>hello <strong>world</strong></p>`,
			want: `<p>hello <strong>world</strong></p>`,
		},
		{
			name: "no-op empty string",
			in:   ``,
			want: ``,
		},
		{
			name: "escape order does not double-escape",
			in:   `<p><![CDATA[&lt;]]></p>`,
			want: `<p>&amp;lt;</p>`,
		},
		{
			name: "ri:page self-closing expanded",
			in:   `<ac:link><ri:page ri:space-key="X" ri:content-title="Y"/></ac:link>`,
			want: `<ac:link><ri:page ri:space-key="X" ri:content-title="Y"></ri:page></ac:link>`,
		},
		{
			name: "ri:attachment and ri:user self-closing expanded",
			in:   `<ac:image><ri:attachment ri:filename="a.png"/></ac:image><ac:link><ri:user ri:account-id="u"/></ac:link>`,
			want: `<ac:image><ri:attachment ri:filename="a.png"></ri:attachment></ac:image><ac:link><ri:user ri:account-id="u"></ri:user></ac:link>`,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := Preprocess(tc.in)
			if got != tc.want {
				t.Errorf("Preprocess(%q)\n got:  %q\n want: %q", tc.in, got, tc.want)
			}
		})
	}
}
