package main

// The exit location's site, per node: where a node's exit is measured
// through (internal/locate). A node that leads into a home network is asked
// a site of that network's, or one that names the place in words; the
// others keep the default's. See .Codex/specs/bowel-locate-targets.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/locate"
)

// nodeLocateTarget is the site node's exit is measured through: "" is the
// default's.
func (u *UI) nodeLocateTarget(node string) string {
	return u.shownSettings().NodeLocateTargets[node]
}

// locateDefaultLabel names the site every node without its own is measured
// through.
func (u *UI) locateDefaultLabel() string {
	if t, ok := locate.NewTarget(u.shownSettings().LocateTarget); ok {
		return t.Host()
	}
	return locate.DefaultTarget.Label()
}

// setLocateTarget has node's exit measured through address from now on, ""
// being the default's; the node is measured again at once.
func (u *UI) setLocateTarget(node, address string) {
	if u.app == nil {
		return
	}
	if err := u.app.setNodeLocateTarget(node, address); err != nil {
		u.setToast(err.Error())
	}
}

// locateMenu is the menu of a node's exit location: the default, the
// presets, and a dialog for another address.
func (u *UI) locateMenu(node string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		current := u.nodeLocateTarget(node)
		m.Item(i18n.T("跟随默认", "Follow the default")).ID("locate:default").Radio(current == "").
			Subtitle(fmt.Sprintf(i18n.T("经 %s 测出口位置", "The exit is measured via %s"), u.locateDefaultLabel())).
			OnClick(func() { u.setLocateTarget(node, "") })
		m.Separator()
		for _, t := range locate.Presets {
			t := t
			m.Item(t.Label()).ID("locate:" + t.URL).Radio(current == t.URL).Subtitle(t.URL).
				OnClick(func() { u.setLocateTarget(node, t.URL) })
		}
		m.Separator()
		m.Item(i18n.T("测试位置…", "Test location…")).ID("locate:custom").
			Subtitle(i18n.T("换一个站点，或填一个地址", "Another site, or an address of your own")).
			OnClick(func() { u.openLocateDialog(node) })
	}
}

// openLocateDialog opens the site dialog of node.
func (u *UI) openLocateDialog(node string) {
	h := &u.home
	h.locateNode.Set(node)
	h.locateNew.Set("")
	h.locateErr.Set("")
	h.locateOpen.Set(true)
}

// locateDialog is the dialog openLocateDialog opens: the default, the
// presets, the node's own address when it is none of them, and a field for
// another.
func (u *UI) locateDialog(p *pal) {
	h := &u.home
	ui.Dialog(h.locateOpen, func(panel ui.Element) {
		panel.Key("locate-dialog")
		dialogBox(panel, p, 460, func() {
			node := h.locateNode.Peek()
			name := node
			if n, ok := u.node(node); ok {
				name = n.Display
			}
			dialogTitle(p, func() string {
				return fmt.Sprintf(i18n.T("%s 的出口位置测试站", "Exit location site of %s"), name)
			})
			dialogText(p, i18n.T("经这个节点打开它，看出口在哪。连到家里网络的节点可以指向路由器，或一个回显地址和地名的国内站；其余照默认。", "Opened through the node to see where it leaves. A node into a home network can point at its router, or a Chinese site that echoes the address and the place's name; the others keep the default."))
			current := func() string { return u.nodeLocateTarget(h.locateNode.Get()) }
			options := func() []locate.Target {
				list := []locate.Target{{Name: i18n.T("跟随默认", "Follow the default")}}
				list = append(list, locate.Presets...)
				if c := current(); c != "" && !slices.ContainsFunc(locate.Presets, func(t locate.Target) bool { return t.URL == c }) {
					if t, ok := locate.NewTarget(c); ok {
						list = append(list, t)
					}
				}
				return list
			}
			ui.Dynamic(func() {
				for _, t := range options() {
					t := t
					on := t.URL == current()
					ui.Row().Key("locate:"+t.URL).Style(style.Gap(10), style.Padding(7, 0), style.Align(style.Center), style.BorderColor(p.hair2), ruleB(p)).Children(func() {
						ui.Column().Style(style.Gap(1), style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0)).Children(func() {
							ui.Text(t.Label()).Style(style.FontSize(textBody), style.FontWeight(600), style.TextColor(p.ink), style.MaxLines(1), style.Ellipsis("…"))
							url := t.URL
							if url == "" {
								url = fmt.Sprintf(i18n.T("经 %s 测", "Measured via %s"), u.locateDefaultLabel())
							}
							ui.Text(url).Style(style.FontSize(textLabel), style.TextColor(p.mute), style.MaxLines(1), style.Ellipsis("…")).Tooltip(url)
						})
						if on {
							ui.Text(i18n.T("正在用", "In use")).Style(style.FontSize(textLabel), style.FontWeight(600), style.TextColor(p.ink2), style.NoWrap(true), style.NoShrink(true))
							return
						}
						btn(p, i18n.T("用这个", "Use this")).Style(style.NoShrink(true)).OnClick(func() { u.setLocateTarget(h.locateNode.Peek(), t.URL) })
					})
				}
			})
			add := func() {
				address := strings.TrimSpace(h.locateNew.Peek())
				if address == "" {
					return
				}
				if _, ok := locate.NewTarget(address); !ok {
					h.locateErr.Set(i18n.T("要写成 http 或 https 链接，如 http://192.168.2.1/", "Write it as an http or https link, as http://192.168.2.1/"))
					return
				}
				h.locateNew.Set("")
				h.locateErr.Set("")
				u.setLocateTarget(h.locateNode.Peek(), address)
			}
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				label := i18n.T("网址，比如 http://192.168.2.1/", "An address, like http://192.168.2.1/")
				in := ui.TextInput(h.locateNew).Placeholder(label).OnSubmit(add)
				ctlField(in.Key("locate-new").Label(label), p, ctlM).Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.MinWidth(0))
				button(p, i18n.T("添加", "Add"), ctlPlain, ctlM).Disabled(func() bool { return strings.TrimSpace(h.locateNew.Get()) == "" }).OnClick(add)
			})
			ui.Show(func() bool { return h.locateErr.Get() != "" }, func() {
				ui.Text(h.locateErr.Get()).Style(style.FontSize(textMeta), style.TextColor(p.signal))
			})
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if current() != "" {
					btn(p, i18n.T("跟随默认", "Follow the default")).OnClick(func() { u.setLocateTarget(h.locateNode.Peek(), "") })
				}
				ui.Spacer()
				button(p, i18n.T("完成", "Done"), ctlPlain, ctlM).OnClick(func() { h.locateOpen.Set(false) })
			})
		})
	})
}
