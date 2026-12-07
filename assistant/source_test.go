package assistant

import "testing"

func TestSourceRefsKeepsSuitableDocumentsOnce(t *testing.T) {
	grades := []gradeResponse{
		{Number: 1, Grade: "годится"},
		{Number: 2, Grade: "годится"},
		{Number: 3, Grade: "не разобрана"},
		{Number: 4, Grade: "не подходит"},
	}
	meta := map[int]sourceResponse{
		1: {ID: 7, Title: " программа.docx ", Kind: "docx"},
		2: {ID: 7, Title: "программа.docx", Kind: "docx"},
		3: {ID: 8, Title: "темы.csv", Kind: "csv"},
		4: {ID: 9, Title: "чужое.pdf", Kind: "pdf"},
	}
	texts := map[int]string{1: "первый кусок", 2: "второй кусок", 3: "чужой"}
	refs := sourceRefs("Ответ есть.", grades, meta, texts)
	if len(refs) != 1 || refs[0].ID != 7 || refs[0].Title != "программа.docx" || refs[0].Kind != "docx" {
		t.Fatalf("%#v", refs)
	}
	if len(refs[0].Fragments) != 2 || refs[0].Fragments[0] != "первый кусок" || refs[0].Fragments[1] != "второй кусок" {
		t.Fatalf("%#v", refs[0].Fragments)
	}
}

func TestSourceRefsUsesUnreadDocumentsWhenNothingFits(t *testing.T) {
	grades := []gradeResponse{{Number: 1, Grade: "не разобрана"}}
	meta := map[int]sourceResponse{1: {ID: 3, Title: "заметка.txt", Kind: "txt"}}
	refs := sourceRefs("Ответ есть.", grades, meta, map[int]string{1: "заметка"})
	if len(refs) != 1 || refs[0].ID != 3 || len(refs[0].Fragments) != 1 {
		t.Fatalf("%#v", refs)
	}
	if sourceRefs(refusal, grades, meta, nil) != nil {
		t.Fatal("refusal kept a source")
	}
}
