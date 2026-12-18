package htmlmd

import "testing"

func TestFromHTML(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty input",
			in:   "",
			want: "",
		},
		{
			name: "whitespace only",
			in:   " \n\t  ",
			want: "",
		},
		{
			name: "empty paragraphs are omitted",
			in:   "<p></p><p> </p><p>\n</p>",
			want: "",
		},
		{
			name: "paragraphs are separated by one blank line",
			in:   "<p>one</p>\n<p>two</p><p></p><p>three</p>",
			want: "one\n\ntwo\n\nthree",
		},
		{
			name: "headings h1 to h6",
			in:   "<h1>One</h1><h2>Two</h2><h3>Three</h3><h4>Four</h4><h5>Five</h5><h6>Six</h6>",
			want: "# One\n\n## Two\n\n### Three\n\n#### Four\n\n##### Five\n\n###### Six",
		},
		{
			name: "emphasis marks",
			in:   "<p><strong>bold</strong> <b>bold b</b> <em>em</em> <i>em i</i> <s>strike</s> <strike>strike2</strike> <del>del</del> <u>under</u></p>",
			want: "**bold** **bold b** *em* *em i* ~~strike~~ ~~strike2~~ ~~del~~ <u>under</u>",
		},
		{
			name: "nested emphasis",
			in:   `<p><strong><em>both</em></strong> and <strong>bold <em>part</em></strong></p>`,
			want: "***both*** and **bold *part***",
		},
		{
			name: "inline code",
			in:   "<p>Use <code>fmt.Println()</code> now and <code>a`b</code></p>",
			want: "Use `fmt.Println()` now and ``a`b``",
		},
		{
			name: "inline code with backticks at the edge",
			in:   "<p><code>`x`</code> and <code> a </code></p>",
			want: "`` `x` `` and `  a  `",
		},
		{
			name: "links",
			in:   `<p><a href="https://example.com">Example</a> <a href="/docs" title="Docs">Read</a> <a>No href</a> <a href="">Empty href</a></p>`,
			want: `[Example](https://example.com) [Read](/docs "Docs") No href Empty href`,
		},
		{
			name: "link with markdown content",
			in:   `<p><a href="/x"><strong>Bold link</strong></a></p>`,
			want: "[**Bold link**](/x)",
		},
		{
			name: "images",
			in:   `<p><img src="/image.png" alt="Sample image"></p><p><img src="a.png" alt=""></p>`,
			want: "![Sample image](/image.png)\n\n![](a.png)",
		},
		{
			name: "line break and horizontal rule",
			in:   "<p>line one<br>line two</p><hr><p>after</p>",
			want: "line one  \nline two\n\n---\n\nafter",
		},
		{
			name: "code block with language",
			in:   "<pre><code class=\"language-go\">fmt.Println(\"hi\")\n</code></pre>",
			want: "```go\nfmt.Println(\"hi\")\n```",
		},
		{
			name: "code block without language",
			in:   "<pre><code>plain\n  indented</code></pre>",
			want: "```\nplain\n  indented\n```",
		},
		{
			name: "code block fence is longer than backticks inside",
			in:   "<pre><code class=\"language-md\">```go\nx := 1\n```</code></pre>",
			want: "````md\n```go\nx := 1\n```\n````",
		},
		{
			name: "blockquote",
			in:   "<blockquote><p>first</p><p>second</p></blockquote>",
			want: "> first\n>\n> second",
		},
		{
			name: "nested blockquote",
			in:   "<blockquote><p>outer</p><blockquote><p>inner</p></blockquote></blockquote>",
			want: "> outer\n>\n> > inner",
		},
		{
			name: "unordered list",
			in:   "<ul><li><p>one</p></li><li><p>two</p></li></ul>",
			want: "- one\n- two",
		},
		{
			name: "nested unordered list",
			in:   "<ul><li><p>parent</p><ul><li><p>child</p></li><li><p>child two</p></li></ul></li><li><p>next</p></li></ul>",
			want: "- parent\n  - child\n  - child two\n- next",
		},
		{
			name: "ordered list and start attribute",
			in:   `<ol start="3"><li><p>three</p></li><li><p>four</p></li></ol>`,
			want: "3. three\n4. four",
		},
		{
			name: "nested ordered list",
			in:   "<ol><li><p>one</p><ol><li><p>one a</p></li></ol></li><li><p>two</p></li></ol>",
			want: "1. one\n  1. one a\n2. two",
		},
		{
			name: "list item with multiple paragraphs",
			in:   "<ul><li><p>first</p><p>second</p></li></ul>",
			want: "- first\n\n  second",
		},
		{
			name: "task list",
			in: `<ul data-type="taskList">
  <li data-type="taskItem" data-checked="true">
    <label><input type="checkbox" checked="checked"><span></span></label>
    <div><p>done</p></div>
  </li>
  <li data-type="taskItem" data-checked="false">
    <label><input type="checkbox"><span></span></label>
    <div><p>todo</p></div>
  </li>
</ul>`,
			want: "- [x] done\n- [ ] todo",
		},
		{
			name: "nested task list",
			in: `<ul data-type="taskList">
  <li data-type="taskItem" data-checked="true">
    <label><input type="checkbox" checked="checked"><span></span></label>
    <div>
      <p>parent</p>
      <ul data-type="taskList">
        <li data-type="taskItem" data-checked="false">
          <label><input type="checkbox"><span></span></label>
          <div><p>child</p></div>
        </li>
      </ul>
    </div>
  </li>
  <li data-type="taskItem" data-checked="false">
    <label><input type="checkbox"><span></span></label>
    <div><p>next</p></div>
  </li>
</ul>`,
			want: "- [x] parent\n  - [ ] child\n- [ ] next",
		},
		{
			name: "task list checked input fallback",
			in:   `<ul data-type="taskList"><li data-type="taskItem"><label><input type="checkbox" checked="checked"><span></span></label><div><p>checked</p></div></li></ul>`,
			want: "- [x] checked",
		},
		{
			name: "table",
			in: `<table><tbody>
  <tr><th><p>Name</p></th><th><p>Value</p></th></tr>
  <tr><td><p>alpha</p></td><td><p>1</p></td></tr>
  <tr><td><p>beta</p></td><td><p>2</p></td></tr>
</tbody></table>`,
			want: "| Name | Value |\n| --- | --- |\n| alpha | 1 |\n| beta | 2 |",
		},
		{
			name: "table escapes pipes and converts line breaks",
			in:   `<table><tbody><tr><th><p>a | b</p></th><th><p>c</p></th></tr><tr><td><p>x<br>y</p></td><td><p>|</p></td></tr></tbody></table>`,
			want: "| a \\| b | c |\n| --- | --- |\n| x<br>y | \\| |",
		},
		{
			name: "table with multiple cell paragraphs uses br",
			in:   `<table><tbody><tr><td><p>a</p><p>b</p></td></tr></tbody></table>`,
			want: "| a<br>b |\n| --- |",
		},
		{
			name: "table with colspan falls back to html",
			in:   `<table><tbody><tr><th colspan="2"><p>Wide</p></th></tr><tr><td><p>a</p></td><td><p>b</p></td></tr></tbody></table>`,
			want: `<table><tbody><tr><th colspan="2"><p>Wide</p></th></tr><tr><td><p>a</p></td><td><p>b</p></td></tr></tbody></table>`,
		},
		{
			name: "table with rowspan falls back to html",
			in:   `<table><tbody><tr><td rowspan="2"><p>a</p></td><td><p>b</p></td></tr><tr><td><p>c</p></td></tr></tbody></table>`,
			want: `<table><tbody><tr><td rowspan="2"><p>a</p></td><td><p>b</p></td></tr><tr><td><p>c</p></td></tr></tbody></table>`,
		},
		{
			name: "table with colspan 1 stays a markdown table",
			in:   `<table><tbody><tr><th colspan="1" rowspan="1"><p>H</p></th></tr><tr><td colspan="1" rowspan="1"><p>c</p></td></tr></tbody></table>`,
			want: "| H |\n| --- |\n| c |",
		},
		{
			name: "unknown tags keep their content",
			in:   "<custom><p>block</p></custom><p>before <mark>marked</mark> after</p>",
			want: "block\n\nbefore marked after",
		},
		{
			name: "script and style are dropped",
			in:   "<p>keep<script>alert(1)</script> <style>.x{}</style>this</p><script>bad()</script>",
			want: "keep this",
		},
		{
			name: "whitespace is collapsed around inline elements",
			in:   "<p>\n  Hello\n  <strong>  world  </strong>\n  and\n  <em>friends</em>!\n</p>",
			want: "Hello **world** and *friends*!",
		},
		{
			name: "whitespace between inline elements is preserved",
			in:   "<p><strong>a</strong>\n<em>b</em> <code>c</code></p>",
			want: "**a** *b* `c`",
		},
		{
			name: "no space is invented between adjacent inline elements",
			in:   "<p><strong>a</strong><em>b</em></p>",
			want: "**a***b*",
		},
		{
			name: "entities are decoded",
			in:   "<p>A &amp; B &lt; C &quot;quoted&quot;</p>",
			want: "A & B < C \"quoted\"",
		},
		{
			name: "hard break in list and blockquote",
			in:   "<ul><li><p>a<br>b</p></li></ul><blockquote><p>c<br>d</p></blockquote>",
			want: "- a  \n  b\n\n> c  \n> d",
		},
		{
			name: "table without explicit tbody",
			in:   "<table><tr><th><p>H1</p></th><th><p>H2</p></th></tr><tr><td><p>a</p></td><td><p>b</p></td></tr></table>",
			want: "| H1 | H2 |\n| --- | --- |\n| a | b |",
		},
		{
			name: "table rows are padded to the widest row",
			in:   "<table><tbody><tr><th><p>H1</p></th><th><p>H2</p></th></tr><tr><td><p>a</p></td></tr></tbody></table>",
			want: "| H1 | H2 |\n| --- | --- |\n| a |  |",
		},
		{
			name: "top-level inline content becomes a paragraph",
			in:   "plain <strong>text</strong>\n<span>more</span>",
			want: "plain **text** more",
		},
		{
			name: "whitespace between blocks adds no paragraph",
			in:   "<h1>Title</h1>\n\n  <p>body</p>\n  <ul><li><p>item</p></li></ul>\n",
			want: "# Title\n\nbody\n\n- item",
		},
		{
			name: "empty list item keeps its marker",
			in:   "<ul><li><p></p></li><li><p>item</p></li></ul>",
			want: "-\n- item",
		},
		{
			name: "task item with data-checked false",
			in:   `<ul data-type="taskList"><li data-type="taskItem" data-checked="false"><label><input type="checkbox"><span></span></label><div><p>open</p></div></li></ul>`,
			want: "- [ ] open",
		},
		{
			name: "list in blockquote",
			in:   "<blockquote><p>intro</p><ul><li><p>a</p></li><li><p>b</p></li></ul></blockquote>",
			want: "> intro\n>\n> - a\n> - b",
		},
		{
			name: "inline unknown tag is transparent",
			in:   "<p>a <foo>inside</foo> b</p>",
			want: "a inside b",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FromHTML(tt.in); got != tt.want {
				t.Errorf("FromHTML(%q)\n got: %q\nwant: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFromHTMLFullDocument(t *testing.T) {
	in := `<h1>メモ</h1>
<p>本文 &amp; <strong>強調</strong>、<em>斜体</em>、<u>下線</u>、<a href="https://example.com" title="例">リンク</a>。</p>
<ul>
  <li><p>親</p>
    <ul><li><p>子</p></li></ul>
  </li>
  <li><p>次</p></li>
</ul>
<blockquote><p>引用</p></blockquote>
<pre><code class="language-js">const x = 1</code></pre>
<table><tbody><tr><th><p>列</p></th></tr><tr><td><p>値</p></td></tr></tbody></table>`
	want := "# メモ\n\n" +
		"本文 & **強調**、*斜体*、<u>下線</u>、[リンク](https://example.com \"例\")。\n\n" +
		"- 親\n  - 子\n- 次\n\n" +
		"> 引用\n\n" +
		"```js\nconst x = 1\n```\n\n" +
		"| 列 |\n| --- |\n| 値 |"
	if got := FromHTML(in); got != want {
		t.Errorf("FromHTML(full document)\n got: %q\nwant: %q", got, want)
	}
}
