package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// version uses semantic-looking three-part numbers. User-facing tags are
// v0.3.1, v0.3.2, …; keep frontend/src/main.js and wails.json in sync.
const version = "0.3.3"

func printCLI(value any, err error) {
	if err != nil {
		data, _ := json.Marshal(map[string]any{"ok": false, "error": map[string]any{"code": "browser_error", "message": err.Error()}})
		fmt.Println(string(data))
		os.Exit(1)
	}
	data, _ := json.Marshal(map[string]any{"ok": true, "data": value})
	fmt.Println(string(data))
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--mcp" {
			if err := runMCP(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
		if arg == "--version" {
			fmt.Printf("eleme-agent v%s\n", version)
			return
		}
		if arg == "--help" || arg == "-h" {
			fmt.Print("饿了么 Agent v" + version + "\n\n")
			fmt.Print("  eleme-agent.exe                 打开桌面实时进度面板\n")
			fmt.Print("  eleme-agent.exe --mcp           启动本地 MCP stdio 服务供 Agent 调用\n")
			fmt.Print("  eleme-agent.exe --track         读取当前官方订单页，输出 JSON（只读）\n")
			fmt.Print("  eleme-agent.exe --observe       观察当前官方页面文字和可操作控件，输出 JSON（只读）\n")
			fmt.Print("  eleme-agent.exe --version       显示版本\n")
			return
		}
		if arg == "--track" || arg == "--snapshot" {
			manager := NewBrowserManager()
			defer manager.Close()
			tracker, err := manager.LiveTracker(context.Background())
			printCLI(tracker, err)
			return
		}
		if arg == "--observe" {
			manager := NewBrowserManager()
			defer manager.Close()
			view, err := manager.Observe(context.Background(), 8000, 120)
			printCLI(view, err)
			return
		}
	}

	app := NewApp()
	err := wails.Run(&options.App{
		Title:     "饿了么 Agent",
		Width:     1240,
		Height:    850,
		MinWidth:  1040,
		MinHeight: 700,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 247, G: 248, B: 250, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
