package cli

func commandSpecs() []cmdSpec {
	lib := "--library <library>  対象ライブラリのIDまたは名前。登録が1つなら省略できる"
	return []cmdSpec{
		{
			noun: "status", usage: "prisma status",
			summary: "端末の状態と登録ライブラリを表示する",
			run:     (*app).runStatus,
		},
		{
			noun: "update", usage: "prisma update [--check]",
			summary: "CLI の新しいバージョンを確認し、見つかれば更新する",
			bools:   []string{"check"},
			flagHelp: []string{
				"--check  確認だけして、更新はしない",
			},
			skipUpdateCheck: true,
			run:             (*app).runUpdate,
		},
		{
			noun: "library", verb: "list", usage: "prisma library list",
			summary: "登録済みライブラリを一覧する",
			run:     (*app).runLibraryList,
		},
		{
			noun: "library", verb: "add", usage: "prisma library add <folder>",
			summary: "フォルダをライブラリとして登録する。Prismaのライブラリでなければ作成する",
			run:     (*app).runLibraryAdd,
		},
		{
			noun: "library", verb: "create", usage: "prisma library create <name>",
			summary: "新しいライブラリを作成して登録する",
			run:     (*app).runLibraryCreate,
		},
		{
			noun: "library", verb: "remove", usage: "prisma library remove <library>",
			summary: "ライブラリの登録を外す。フォルダとファイルは残る",
			run:     (*app).runLibraryRemove,
		},
		{
			noun: "notebook", verb: "list", usage: "prisma notebook list [--library <library>]",
			summary: "ノートブックを一覧する",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runNotebookList,
		},
		{
			noun: "notebook", verb: "create", usage: "prisma notebook create --name <name> [--parent <notebook>] [--library <library>]",
			summary: "ノートブックを作成する",
			values:  []string{"library", "name", "parent"},
			flagHelp: []string{
				"--name <name>          ノートブックの名前",
				"--parent <notebook>    親ノートブックのIDまたはパス。省略するとライブラリの直下",
				lib,
			},
			run: (*app).runNotebookCreate,
		},
		{
			noun: "notebook", verb: "rename", usage: "prisma notebook rename <notebook> --name <name> [--library <library>]",
			summary: "ノートブックの名前を変える",
			values:  []string{"library", "name"}, flagHelp: []string{"--name <name>  新しい名前", lib},
			run: (*app).runNotebookRename,
		},
		{
			noun: "memo", verb: "list", usage: "prisma memo list [--notebook <notebook>] [--include-sub] [--tag <tag>] [--limit <n>] [--library <library>]",
			summary: "メモを一覧する",
			values:  []string{"library", "notebook", "tag", "limit"}, bools: []string{"include-sub"},
			flagHelp: []string{
				"--notebook <notebook>  ノートブックのIDまたはパスで絞り込む",
				"--include-sub          指定したノートブックの下位も含める",
				"--tag <tag>            タグで絞り込む",
				"--limit <n>            先頭から n 件だけ返す",
				lib,
			},
			run: (*app).runMemoList,
		},
		{
			noun: "memo", verb: "search", usage: "prisma memo search <query> [--tag <tag>] [--limit <n>] [--library <library>]",
			summary: "メモを検索する",
			values:  []string{"library", "tag", "limit"},
			flagHelp: []string{
				"--tag <tag>  タグで絞り込む",
				"--limit <n>  最大件数。既定は20",
				lib,
			},
			run: (*app).runMemoSearch,
		},
		{
			noun: "memo", verb: "get", usage: "prisma memo get <memo> [--html|--raw] [--library <library>]",
			summary: "メモを表示する。既定は本文を Markdown にしたもの",
			values:  []string{"library"}, bools: []string{"html", "raw"},
			flagHelp: []string{
				"--html  本文を HTML のまま返す",
				"--raw   メモファイル全体を返す",
				lib,
			},
			run: (*app).runMemoGet,
		},
		{
			noun: "memo", verb: "path", usage: "prisma memo path <memo> [--library <library>]",
			summary: "メモファイルの絶対パスを表示する",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runMemoPath,
		},
		{
			noun: "memo", verb: "create", usage: "prisma memo create [--title <title>] [--notebook <notebook>] [--library <library>]",
			summary: "空のメモファイルを作り、IDとパスを返す",
			values:  []string{"library", "notebook", "title"},
			flagHelp: []string{
				"--title <title>        タイトル。省略すると空",
				"--notebook <notebook>  置き場所。省略するとライブラリ直下",
				lib,
			},
			run: (*app).runMemoCreate,
		},
		{
			noun: "memo", verb: "touch", usage: "prisma memo touch <memo> [--library <library>]",
			summary: "HTMLを直接編集したあとに prisma:updated を現在時刻へ更新する",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runMemoTouch,
		},
		{
			noun: "memo", verb: "tag", usage: "prisma memo tag <memo> [--add <tag>]... [--remove <tag>]... [--clear] [--library <library>]",
			summary: "メモのタグを追加・削除する",
			values:  []string{"library", "add", "remove"}, bools: []string{"clear"},
			flagHelp: []string{
				"--add <tag>     追加するタグ。複数回指定できる",
				"--remove <tag>  削除するタグ。複数回指定できる",
				"--clear         タグをすべて外す",
				lib,
			},
			run: (*app).runMemoTag,
		},
		{
			noun: "memo", verb: "check", usage: "prisma memo check <memo> [--library <library>]",
			summary: "メモファイルのメタ情報・タグ・画像参照を検査する",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runMemoCheck,
		},
		{
			noun: "memo", verb: "move", usage: "prisma memo move <memo> --to <notebook> [--library <library>]",
			summary: "メモを別のノートブックへ移す。--unfiled でライブラリ直下へ移す",
			values:  []string{"library", "to"}, bools: []string{"unfiled"},
			flagHelp: []string{
				"--to <notebook>  移動先のノートブック",
				"--unfiled        ライブラリ直下へ移す",
				lib,
			},
			run: (*app).runMemoMove,
		},
		{
			noun: "memo", verb: "trash", usage: "prisma memo trash <memo> [--library <library>]",
			summary: "メモをごみ箱へ移す",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runMemoTrash,
		},
		{
			noun: "memo", verb: "duplicate", usage: "prisma memo duplicate <memo> [--library <library>]",
			summary: "メモを複製する",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runMemoDuplicate,
		},
		{
			noun: "attach", verb: "add", usage: "prisma attach add <memo> <file> [--library <library>]",
			summary: "ファイルを .prisma/attachments に保存し、メモから使う相対srcを返す",
			values:  []string{"library"}, flagHelp: []string{lib},
			run: (*app).runAttachAdd,
		},
	}
}
