# Pure Native GPU Rendering with MyGo and lobe-mygo

We build the entire GUI on `github.com/egoist/mygo` (Native GPU mode, `CGO_ENABLED=0`) and `github.com/lobehub/lobe-mygo`, with zero WebView and zero Node.js runtime. This gives native startup speed, consistent light/dark design tokens, and shared visual/runtime conventions with the companion `mygo-app` codebase.

## Considered Options

- **WebView-based GUI (MyGo WebView / Wails / Electron / Tauri)**: Rejected because embedding a browser engine adds heavy runtime overhead and breaks the pure Native GPU constraint.
- **Pure `egoist/mygo` without `lobe-mygo`**: Rejected because rebuilding theme tokens, Lucide icons, tags, scroll areas, and standard desktop controls from scratch adds unnecessary UI boilerplate for a minimalist tool.
