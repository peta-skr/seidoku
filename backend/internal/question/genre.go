package question

import (
	"encoding/json"
	"fmt"
	"strings"
)

// genres は、記事に付けられるジャンルの一覧。schema.json の genre の enum から読む。
// 一覧を Go にも書くと、片方だけに足したときに、LLM が正しく選んだジャンルを捨ててしまうため。
// プログラムの開始時に1回だけ作る。
var genres = mustReadGenres(schemaJSON)

// mustReadGenres は、JSON Schema の data から、genre の enum を読んで返す。
// 読めないときと、一覧が空のときは panic する（理由は mustSplitSchema と同じ）。
func mustReadGenres(data []byte) []string {
	var schema struct {
		Properties struct {
			Genre struct {
				Enum []string `json:"enum"`
			} `json:"genre"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		panic(fmt.Sprintf("question: schema.json からジャンルの一覧を読めない: %v", err))
	}
	if len(schema.Properties.Genre.Enum) == 0 {
		panic("question: schema.json にジャンルの一覧がない")
	}
	return schema.Properties.Genre.Enum
}

// findGenre は、LLM が返した name に当たるジャンルを、一覧の表記で返す。一覧になければ、空文字と false を返す。
//
// 大文字と小文字の違いは無視する。Claude 5.5 以前のモデルでは、大文字と小文字が enum と違って返ることがあるため。
// 今のモデルでは起きないはずだが、モデルを変えても困らないように、区別しないままにする
// （https://platform.claude.com/docs/en/build-with-claude/structured-outputs/earlier-models の Enum value capitalization）。
func findGenre(name string) (string, bool) {
	for _, genre := range genres {
		if strings.EqualFold(genre, name) {
			return genre, true
		}
	}
	return "", false
}
