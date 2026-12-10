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
