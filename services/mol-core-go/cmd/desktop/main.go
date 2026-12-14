package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ra3-molstudio/services/mol-core-go/internal/apiserver"
	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/version"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

//go:embed web/index.html
var embeddedUI []byte

// DesktopApp is the zero-login local MyGo v0.11.1 Native GPU launcher (zero multi-tenant).
type DesktopApp struct {
	projects     *workspace.Store
	localURL     string
	remoteURL    string
	useRemote    bool
	newProjName  string
	statusMsg    string
	activeTab    int
	list         []workspace.Project
	activeProjID string
	items        []workspace.Item
	workbenchWin *mygo.Window
}

func NewDesktopApp(projects *workspace.Store, localURL string) *DesktopApp {
	app := &DesktopApp{
		projects:  projects,
		localURL:  localURL,
		remoteURL: "http://127.0.0.1:8080",
		statusMsg: "本地科研模式就绪 · 免登录即用",
	}
	app.refreshLocal()
	return app
}

func (a *DesktopApp) refreshLocal() {
	sub := auth.LocalUser().Sub
	a.list, a.activeProjID = a.projects.ListForUser(sub)
	if a.activeProjID != "" {
		items, err := a.projects.ListItems(sub, a.activeProjID)
		if err != nil {
			a.statusMsg = "读取项目记录失败: " + err.Error()
		} else {
			a.items = items
		}
	}
}

func (a *DesktopApp) targetURL(pathOrHash string) string {
	base := a.localURL
	if a.useRemote && strings.TrimSpace(a.remoteURL) != "" {
		base = strings.TrimRight(strings.TrimSpace(a.remoteURL), "/")
	}
	if strings.HasPrefix(pathOrHash, "/") {
		return base + pathOrHash
	}
	if pathOrHash != "" {
		return base + "/#" + strings.TrimPrefix(pathOrHash, "#")
	}
	return base
}

func (a *DesktopApp) openWorkbench(pathOrHash string) {
	url := a.targetURL(pathOrHash)
	if !mygo.WebViewAvailable() {
		a.statusMsg = "未检测到 WebView，请在浏览器访问: " + url
		return
	}
	a.workbenchWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "RA3·MolStudio " + version.String,
		URL:             url,
		Width:           1400,
		Height:          880,
		MinWidth:        980,
		MinHeight:       640,
		BackgroundColor: "#f5f5f5",
	})
	a.statusMsg = "已打开 -> " + url
}

func (a *DesktopApp) View(c *ui.Context) {
	c.Root().Background(ui.Hex("#f5f5f5"))
	ui.Column(c).Fill().Padding(20).Gap(12).Children(func() {
		ui.Row(c).Background(ui.Hex("#ffffff")).Padding(14).Gap(12).Children(func() {
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "RA3·MolStudio "+version.String).FontSize(19).Bold()
				ui.Text(c, "纯 Go 零 CGO · 本地免登录 / 远程 OIDC").FontSize(12)
			})
			ui.Spacer(c)
			if ui.Button(c, "使用文档").Clicked() {
				a.openWorkbench("/docs")
			}
			if ui.PrimaryButton(c, "打开 3D 工作台").Clicked() {
				a.openWorkbench("")
			}
		})

		ui.Row(c).Background(ui.Hex("#ffffff")).Padding(10).Gap(8).Children(func() {
			if ui.Button(c, "催化中心").Clicked() {
				a.openWorkbench("scene-catalytic")
			}
			if ui.Button(c, "DMS 饱和突变").Clicked() {
				a.openWorkbench("pro-dms")
			}
			if ui.Button(c, "生物学审计").Clicked() {
				a.openWorkbench("pro-audit")
			}
			if ui.Button(c, "5DXL 叠合").Clicked() {
				a.openWorkbench("pro-superpose")
			}
			if ui.Button(c, "AI 助手").Clicked() {
				a.openWorkbench("ai-copilot")
			}
		})

		ui.Tabs(c, &a.activeTab, "本地项目", "远程 OIDC 服务")

		ui.Scroll(c).Fill().Children(func() {
			if a.activeTab == 0 {
				a.viewLocalProjects(c)
			} else {
				a.viewRemoteBridge(c)
			}
		})

		ui.Row(c).Background(ui.Hex("#e6f4ff")).Padding(10).Gap(10).Children(func() {
			ui.Text(c, a.statusMsg).FontSize(12)
			ui.Spacer(c)
			ui.Text(c, a.localURL+"  |  /mcp").FontSize(11)
		})
	})
}

func (a *DesktopApp) viewLocalProjects(c *ui.Context) {
	sub := auth.LocalUser().Sub
	ui.Row(c).Gap(12).Children(func() {
		ui.Column(c).Background(ui.Hex("#ffffff")).Padding(14).Gap(8).Children(func() {
			ui.Text(c, "项目列表").FontSize(14).Bold()
			for _, p := range a.list {
				lbl := p.Name
				if p.ID == a.activeProjID {
					lbl = "● " + p.Name
				}
				if ui.Button(c, lbl).Clicked() {
					if _, err := a.projects.SwitchProject(sub, p.ID); err == nil {
						a.refreshLocal()
						a.statusMsg = "已切换: " + p.Name
					}
				}
			}
			ui.Divider(c)
			ui.TextInput(c, &a.newProjName).Placeholder("新项目名称")
			if ui.PrimaryButton(c, "新建项目").Clicked() {
				if p, err := a.projects.CreateProject(sub, a.newProjName, "", "private"); err == nil {
					a.newProjName = ""
					a.refreshLocal()
					a.statusMsg = "已新建: " + p.Name
				}
			}
		})

		ui.Column(c).Background(ui.Hex("#ffffff")).Padding(14).Gap(8).Children(func() {
			ui.Textf(c, "项目记录 (%d)", len(a.items)).FontSize(14).Bold()
			for _, it := range a.items {
				ui.Column(c).Background(ui.Hex("#fafafa")).Padding(8).Gap(2).Children(func() {
					ui.Textf(c, "[%s] %s", strings.ToUpper(it.Kind), it.Title).FontSize(12).Bold()
					ui.Text(c, it.Summary).FontSize(11)
				})
			}
		})
	})
}

func (a *DesktopApp) viewRemoteBridge(c *ui.Context) {
	ui.Column(c).Background(ui.Hex("#ffffff")).Padding(14).Gap(10).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Switch(c, &a.useRemote)
			ui.Text(c, "连接远程 OIDC Web 服务").FontSize(12)
		})
		ui.TextInput(c, &a.remoteURL).Placeholder("https://molstudio.example.edu.cn")
		if ui.PrimaryButton(c, "打开工作台").Clicked() {
			a.openWorkbench("")
		}
	})
}

func main() {
	defaultData := filepath.Join(os.TempDir(), "ra3-molstudio-local-data")
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		defaultData = filepath.Join(home, ".ra3-molstudio")
	}
	dataDir := flag.String("data-dir", defaultData, "Local project directory")
	remote := flag.String("remote", "", "Optional remote OIDC server URL")
	direct := flag.Bool("direct", false, "Open 3D Workbench directly on startup")
	flag.Parse()

	projects, err := workspace.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("init store failed: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("listen loopback failed: %v", err)
	}
	localURL := fmt.Sprintf("http://%s", ln.Addr().String())
	go func() {
		authMgr := auth.NewManager(auth.OIDCConfig{Enabled: false})
		srv := &http.Server{Handler: apiserver.New(authMgr, projects, embeddedUI, "mygo-local-desktop").Handler()}
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("local desktop HTTP server stopped: %v", err)
		}
	}()

	app := NewDesktopApp(projects, localURL)
	if *remote != "" {
		app.remoteURL = *remote
		app.useRemote = true
	}

	mygo.App.WhenReady(func() {
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "工作台", Submenu: []*mygo.MenuItem{
				{Label: "3D 工作台", Accelerator: "CmdOrCtrl+N", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { app.openWorkbench("") }},
				{Label: "DMS 饱和突变", Accelerator: "CmdOrCtrl+1", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { app.openWorkbench("pro-dms") }},
				{Label: "生物学审计", Accelerator: "CmdOrCtrl+2", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { app.openWorkbench("pro-audit") }},
				{Label: "使用文档", Accelerator: "CmdOrCtrl+D", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { app.openWorkbench("/docs") }},
				mygo.Separator(),
				{Role: mygo.RoleClose},
			}},
			{Role: mygo.RoleEditMenu},
		})
		mygo.App.SetMenu(menu)

		if *direct && mygo.WebViewAvailable() {
			app.openWorkbench("")
			return
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "RA3·MolStudio " + version.String,
			Width:           940,
			Height:          620,
			MinWidth:        760,
			MinHeight:       500,
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(app.View),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
