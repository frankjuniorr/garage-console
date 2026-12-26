package tui

import "charm.land/bubbles/v2/key"

func bind(help, desc string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(help, desc))
}

var (
	kQuit    = bind("q", "sair", "q")
	kHelp    = bind("?", "ajuda", "?")
	kTabs    = bind("1-4", "seções", "1", "2", "3", "4")
	kNext    = bind("tab", "próxima aba", "tab")
	kOpen    = bind("enter", "abrir", "enter")
	kBack    = bind("esc", "voltar", "esc", "backspace")
	kRefresh = bind("r", "atualizar", "r")
	kFilter  = bind("/", "filtrar", "/")
	kNew     = bind("n", "novo", "n")
	kDelete  = bind("x", "excluir", "x", "delete")
	kLogout  = bind("L", "encerrar sessão", "L")

	kUpload   = bind("u", "enviar", "u")
	kDownload = bind("d", "baixar", "d")
	kMark     = bind("space", "selecionar", "space")
	kLink     = bind("l", "link temporário", "l")
	kRename   = bind("m", "renomear/mover", "m")
	kFolder   = bind("f", "nova pasta", "f")
	kReadme   = bind("J/K", "rolar README", "J", "K")

	kRead  = bind("r", "leitura", "r")
	kWrite = bind("w", "escrita", "w")
	kOwner = bind("o", "dono", "o")
)

// keyMap adapts a list of bindings to the help bubble.
type keyMap struct{ short, extra []key.Binding }

func (k keyMap) ShortHelp() []key.Binding  { return k.short }
func (k keyMap) FullHelp() [][]key.Binding { return [][]key.Binding{k.short, k.extra} }
