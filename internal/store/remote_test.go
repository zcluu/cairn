package store

import (
	"testing"
)

func TestRemoteFromRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 建一份带页的 deck，遥控页上限才有意义
	if _, err := st.DB.Exec(`INSERT INTO decks(id,project_id,name,pages,rev,created_at,updated_at)
		VALUES('d_test','','放映稿',3,1,'','')`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		_, _ = st.DB.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES('d_test',?,?,'')`,
			i, `<section class="slide"><h1>页</h1></section>`)
	}

	r, err := st.SetRemote("open", 1, "d_test", "viewer-A")
	if err != nil {
		t.Fatal(err)
	}
	if r.From != "viewer-A" {
		t.Fatalf("from lost: %+v", r)
	}

	// 手机端翻页（来源为空），放映端读到后能看到来源已变，才会跟随
	r, err = st.SetRemote("next", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Page != 2 || r.From != "" {
		t.Fatalf("next/from wrong: %+v", r)
	}

	// 放映端自己翻页，来源带回自己
	r, err = st.SetRemote("goto", 3, "", "viewer-A")
	if err != nil {
		t.Fatal(err)
	}
	if r.Page != 3 || r.From != "viewer-A" {
		t.Fatalf("goto/from wrong: %+v", r)
	}
}

// 放映状态靠心跳：open 就亮，close 就灭，但 deck 保留给手机端继续控制。
func TestRemotePresentingLifecycle(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if _, err := st.DB.Exec(`INSERT INTO decks(id,project_id,name,pages,rev,created_at,updated_at)
		VALUES('d_live','','正在讲',2,1,'','')`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		_, _ = st.DB.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES('d_live',?,?,'')`,
			i, `<section class="slide"><h1>页</h1></section>`)
	}

	r, err := st.SetRemote("open", 1, "d_live", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Presenting {
		t.Fatalf("open should mark presenting: %+v", r)
	}

	if _, err := st.SetRemote("close", 0, "", "viewer"); err != nil {
		t.Fatal(err)
	}
	r = st.Remote()
	if r.Presenting {
		t.Fatalf("close should stop presenting: %+v", r)
	}
	if r.DeckID != "d_live" {
		t.Fatalf("close should keep the last deck for the remote: %+v", r)
	}

	// 没有放映过时不能把「最近更新的 deck」当成正在放映
	_, _ = st.DB.Exec(`DELETE FROM settings WHERE key='remote_deck'`)
	if r := st.Remote(); r.DeckID != "" || r.Presenting {
		t.Fatalf("empty remote should not fall back to a deck: %+v", r)
	}
}

// 隐藏页不进遥控：页数、页码、预览标题都按可见页算，不能错位到隐藏页。
func TestRemoteSkipsHiddenPages(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_, _ = st.DB.Exec(`INSERT INTO decks(id,project_id,name,pages,rev,created_at,updated_at)
		VALUES('d_hidden','','有隐藏页',3,1,'','')`)
	pages := []string{
		`<section class="slide"><h1>第一页</h1></section>`,
		`<section class="slide" data-hidden="1"><h1>隐藏页</h1></section>`,
		`<section class="slide"><h1>第三页</h1></section>`,
	}
	for i, html := range pages {
		_, _ = st.DB.Exec(`INSERT INTO deck_pages(deck_id,ord,html,notes) VALUES('d_hidden',?,?,'')`, i+1, html)
	}

	r, err := st.SetRemote("open", 2, "d_hidden", "presenter")
	if err != nil {
		t.Fatal(err)
	}
	if r.Pages != 2 {
		t.Fatalf("visible pages: got %d want 2", r.Pages)
	}
	if r.Title != "第三页" {
		t.Fatalf("preview title: got %q want 第三页", r.Title)
	}

	// 从可见第 1 页往后翻，不能停在隐藏页，也不能越过可见第 2 页
	r, err = st.SetRemote("goto", 1, "", "presenter")
	if err != nil {
		t.Fatal(err)
	}
	r, err = st.SetRemote("next", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Page != 2 || r.Title != "第三页" {
		t.Fatalf("next after hidden page: %+v", r)
	}
	r, err = st.SetRemote("next", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Page != 2 {
		t.Fatalf("page should clamp at 2: %+v", r)
	}
}
