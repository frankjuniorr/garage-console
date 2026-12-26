package tui

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"garage-console/cli/internal/client"
)

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

// --- loading ------------------------------------------------------------

func (m *Model) loadSession() tea.Cmd {
	api := m.api
	session := m.run("", func() (func() tea.Cmd, error) {
		me, err := api.Me(m.ctx)
		return func() tea.Cmd { m.me = me; return nil }, err
	})
	return tea.Batch(session, m.loadBuckets(), m.loadKeys(), m.loadCluster())
}

func (m *Model) loadBuckets() tea.Cmd {
	api := m.api
	return m.run("", func() (func() tea.Cmd, error) {
		list, err := api.Buckets(m.ctx)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd { m.buckets = list; m.fill(); return nil }, nil
	})
}

func (m *Model) loadKeys() tea.Cmd {
	api := m.api
	return m.run("", func() (func() tea.Cmd, error) {
		list, err := api.Keys(m.ctx)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd { m.keys = list; m.fill(); return nil }, nil
	})
}

func (m *Model) loadCluster() tea.Cmd {
	api := m.api
	return m.run("", func() (func() tea.Cmd, error) {
		c, err := api.Cluster(m.ctx)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd { m.cluster = &c; return nil }, nil
	})
}

func (m *Model) openBuckets() tea.Cmd {
	m.bucket, m.listing = nil, nil
	m.show(scBuckets)
	return tea.Batch(m.loadBuckets(), m.loadKeys())
}

func (m *Model) openKeys() tea.Cmd {
	m.show(scKeys)
	return m.loadKeys()
}

func (m *Model) openCluster() tea.Cmd {
	m.show(scCluster)
	return m.loadCluster()
}

// --- forms --------------------------------------------------------------

func (m *Model) ask(title string, submit func() tea.Cmd, fields ...huh.Field) tea.Cmd {
	m.form = huh.NewForm(huh.NewGroup(fields...)).WithTheme(formTheme).WithWidth(min(70, max(30, m.width-10))).WithShowHelp(false)
	m.title, m.onSubmit = title, submit
	return m.form.Init()
}

func (m *Model) confirm(title, text, yes string, action func() tea.Cmd) tea.Cmd {
	ok := false
	cmd := m.ask(title, func() tea.Cmd {
		if !ok {
			return nil
		}
		return action()
	}, huh.NewConfirm().Title(clean(text)).Affirmative(yes).Negative("Cancelar").Value(&ok))
	m.danger = true
	return cmd
}

// --- buckets ------------------------------------------------------------

func (m *Model) visibleBuckets() []client.BucketSummary {
	out := []client.BucketSummary{}
	for _, b := range m.buckets {
		if m.matches(b.Name) {
			out = append(out, b)
		}
	}
	return out
}

func (m *Model) bucketsKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	list := m.visibleBuckets()
	selected := func() (client.BucketSummary, bool) {
		if c := m.table.Cursor(); c >= 0 && c < len(list) {
			return list[c], true
		}
		return client.BucketSummary{}, false
	}
	switch msg.String() {
	case "enter":
		if b, ok := selected(); ok {
			return m.openBucket(b.ID), true
		}
	case "r":
		return tea.Batch(m.loadBuckets(), m.loadKeys(), m.loadCluster()), true
	case "n":
		name := ""
		return m.ask("Criar bucket", func() tea.Cmd { return m.createBucket(name) },
			huh.NewInput().Title("Nome (alias global)").Description("3 a 63: a-z, 0-9, ponto e hífen").Value(&name).Validate(func(s string) error {
				if !bucketName.MatchString(s) {
					return errors.New("nome inválido")
				}
				return nil
			})), true
	case "x", "delete":
		if b, ok := selected(); ok {
			return m.deleteBucket(b.ID, b.Name, b.Objects), true
		}
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) createBucket(name string) tea.Cmd {
	api := m.api
	return m.run("Bucket "+name+" criado. Dê acesso a uma chave.", func() (func() tea.Cmd, error) {
		b, err := api.CreateBucket(m.ctx, name)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd {
			m.bucket, m.prefix = &b, ""
			m.show(scAccess)
			return m.loadBuckets()
		}, nil
	})
}

func (m *Model) deleteBucket(id, name string, objects int64) tea.Cmd {
	if objects > 0 {
		return m.say(fmt.Sprintf("Esvazie o bucket antes: ele ainda tem %s.", plural(objects, "objeto", "objetos")), true)
	}
	api := m.api
	return m.confirm("Excluir "+name+"?", "O bucket e seus aliases serão removidos.", "Excluir bucket", func() tea.Cmd {
		return m.run("Bucket excluído.", func() (func() tea.Cmd, error) {
			if err := api.DeleteBucket(m.ctx, id); err != nil {
				return nil, err
			}
			return func() tea.Cmd { return m.openBuckets() }, nil
		})
	})
}

func (m *Model) openBucket(id string) tea.Cmd {
	api := m.api
	return m.run("", func() (func() tea.Cmd, error) {
		b, err := api.Bucket(m.ctx, id)
		if err != nil {
			return nil, err
		}
		return func() tea.Cmd {
			m.bucket, m.prefix, m.listing = &b, "", nil
			m.show(scFiles)
			return m.loadFiles()
		}, nil
	})
}

// --- keys ---------------------------------------------------------------

func (m *Model) visibleKeys() []client.Key {
	out := []client.Key{}
	for _, k := range m.keys {
		if m.matches(k.Name) {
			out = append(out, k)
		}
	}
	return out
}

func (m *Model) envBlock(id, secret string) string {
	return fmt.Sprintf("AWS_ENDPOINT_URL=%s\nAWS_DEFAULT_REGION=%s\nAWS_ACCESS_KEY_ID=%s\nAWS_SECRET_ACCESS_KEY=%s",
		m.me.S3URL, m.me.Region, id, secret)
}

func (m *Model) keysKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	list := m.visibleKeys()
	selected := func() (client.Key, bool) {
		if c := m.table.Cursor(); c >= 0 && c < len(list) {
			return list[c], true
		}
		return client.Key{}, false
	}
	api := m.api
	switch msg.String() {
	case "enter":
		if k, ok := selected(); ok {
			env := m.envBlock(k.ID, "<sua secret key>")
			m.note = &note{title: "Configuração · " + k.Name, body: env, copy: env}
		}
	case "r":
		return m.loadKeys(), true
	case "n":
		name := ""
		return m.ask("Criar chave", func() tea.Cmd {
			return m.run("", func() (func() tea.Cmd, error) {
				k, err := api.CreateKey(m.ctx, strings.TrimSpace(name))
				if err != nil {
					return nil, err
				}
				return func() tea.Cmd {
					env := m.envBlock(k.ID, k.Secret)
					m.note = &note{title: "Chave criada", body: sErr.Render("Guarde a secret key agora: ela não é mostrada de novo.") + "\n\n" + env, copy: env}
					return m.loadKeys()
				}, nil
			})
		}, huh.NewInput().Title("Nome da chave (ex.: nome do app)").Value(&name).Validate(required("o nome"))), true
	case "x", "delete":
		if k, ok := selected(); ok {
			return m.confirm("Revogar "+clean(k.Name)+"?", "As aplicações que usam essa chave perdem o acesso na hora.", "Revogar chave", func() tea.Cmd {
				return m.run("Chave revogada.", func() (func() tea.Cmd, error) {
					if err := api.DeleteKey(m.ctx, k.ID); err != nil {
						return nil, err
					}
					return m.loadKeys, nil
				})
			}), true
		}
	default:
		return nil, false
	}
	return nil, true
}
