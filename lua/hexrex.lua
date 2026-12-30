-- HexRex
-- Browse, preview and save terminal themes.
--
--   require("plugins.hexrex").setup{ key = "cmd+shift+t" }
--
-- Options, all optional:
--   key        bind "Browse Themes" to this key. No default
--   bin        full path to the hexrex program, if it isn't next to this plugin
--   state_dir  where favorites and saved themes are kept (default ~/.local/state/hexrex)

local M = {}

local ROOT = debug.getinfo(1, "S").source:gsub("^@", ""):match("^(.*)/[^/]+$") or "."
local SHELL = "com.superlogical.terminal.shell"
local LABEL, MODE = "hexrex", "hexrex"
local MAX_BYTES, MAX_AGE = 65536, 600
local SCHEMES = { [""] = true, auto = true, light = true, dark = true }

local function must(value, err)
  if value == nil then error(tostring(err), 0) end
  return value
end

-- Rex has no notices for plugins, so show one in a small floating pane that closes itself.
local function notice(text)
  rex.session.new_layer{ bounds = { 0.62, 0.04, 0.36, 0.12 }, focus = false, layout = rex.layout.block{
    flavor = SHELL, label = "HexRex Notice", options = {
      command = { "/bin/sh", "-c", [[printf '\033[?25l\n  \033[1m%s\033[0m\n  %s' "$1" "$2"; /bin/sleep 2.5]], "sh", "HexRex", text } } } }
end

-- HexRex's pane in this session, and the window that holds `block_id`.
local function look(view, block_id)
  local pane, window
  for _, w in ipairs(view.windows or {}) do
    for _, layer in ipairs(w.layers or {}) do
      for _, b in ipairs(layer.blocks or {}) do
        if b.label == LABEL then pane = pane or b.block_id end
        if b.block_id == block_id then window = w.window_id end
      end
    end
  end
  return pane, window
end

-- HexRex's pane, false if it's gone, or nil if that's unclear.
local function find_pane()
  local ok, view = pcall(rex.session.view, {})
  if not ok or type(view) ~= "table" then return nil end
  return look(view, nil) or false
end

local function readable(path)
  local f = io.open(path, "r")
  local ok = f and f:read(1) ~= nil -- nil for a folder too
  if f then f:close() end
  return ok
end

local function valid_id(s)
  return type(s) == "string" and #s <= 200 and not s:find("%c")
end

-- Exactly <state_dir>/themes/<id>/<Name>. Plain string checks, so special characters in the folder are safe.
local function valid_path(p, state_dir)
  local base = state_dir .. "/themes/"
  if type(p) ~= "string" or #p > 1024 or p:find("%c") or p:sub(1, #base) ~= base then return false end
  local id, name = p:sub(#base + 1):match("^([^/]+)/([^/]+)$")
  return id ~= nil and id ~= "." and id ~= ".." and name ~= "." and name ~= ".."
end

-- The choice waiting in HexRex's save menu, or nil. The file is untrusted: any doubt means no save.
local function read_pending(path, state_dir, block_id)
  local f = io.open(path, "r")
  if not f then return nil end
  local text = f:read(MAX_BYTES + 1)
  f:close()
  if not text or #text > MAX_BYTES then return nil end
  local ok, p = pcall(rex.json.decode, text)
  if not ok or type(p) ~= "table" or p.version ~= 1 then return nil end
  if type(block_id) ~= "string" or p.block_id ~= block_id then return nil end
  local age = type(p.created) == "number" and os.time() - p.created
  if not age or not (age < MAX_AGE and age >= -5) then return nil end
  if type(p.imports) ~= "table" or not valid_id(p.light) or not valid_id(p.dark) or not SCHEMES[p.scheme or 0] then return nil end
  local count = 0
  for _ in pairs(p.imports) do count = count + 1 end
  if count > 2 or count ~= #p.imports then return nil end
  for _, import in ipairs(p.imports) do
    if not valid_path(import, state_dir) or not readable(import) then return nil end
  end
  if count == 0 and p.light == "" and p.dark == "" then return nil end
  return p
end

-- Saves the waiting choice. Returns false if there is none.
local function save(state_dir, block_id)
  local path = state_dir .. "/pending.json"
  local p = read_pending(path, state_dir, block_id)
  -- Delete it first. Then a held Enter can't save twice, and HexRex can tell that its choice was taken.
  if not p or not os.remove(path) then return false end
  for _, import in ipairs(p.imports) do rex.client.queue("client.theme.import", { path = import }) end
  if p.light ~= "" then rex.client.queue("client.setting.themes.light.palette", { value = p.light }) end
  if p.dark ~= "" then rex.client.queue("client.setting.themes.dark.palette", { value = p.dark }) end
  if p.scheme ~= "" then rex.client.queue("client.setting.interface.appearance.scheme", { value = p.scheme }) end
  return true
end

-- Whether Esc would only close a menu or clear a search in HexRex.
local function esc_goes_back(state_dir, block_id)
  local f = io.open(state_dir .. "/esc-goes-back", "r")
  if not f then return false end
  local id = f:read(200)
  f:close()
  return id == block_id
end

local function find_program()
  -- In a downloaded release, where rexpkg puts it, or where Homebrew does.
  for _, path in ipairs{ ROOT .. "/../hexrex", ROOT .. "/../bin/hexrex", ROOT .. "/../../../bin/hexrex" } do
    if readable(path) then return path end
  end
end

-- The program cleans its paths. This must agree with it, because the plugin compares them as text.
local function tidy(path)
  path = path .. "/"
  if path:find("/./", 1, true) or path:find("/../", 1, true) then error("hexrex: a path can't contain /./ or /../", 0) end
  return (path:gsub("/+", "/"):gsub("(.)/$", "%1"))
end

-- An absolute path from an option, without a trailing slash.
local function path_option(opts, name)
  local value = opts[name]
  if value == nil then return nil end
  if type(value) == "string" then
    if value == "~" or value:sub(1, 2) == "~/" then value = (os.getenv("HOME") or "") .. value:sub(2) end
    if value:sub(1, 1) == "/" then return tidy(value) end
  end
  error("hexrex: " .. name .. " must be a full path, such as ~/folder", 0)
end

local function default_state_dir()
  local own, xdg = os.getenv("HEXREX_STATE_DIR"), os.getenv("XDG_STATE_HOME")
  if own and own:sub(1, 1) == "/" then return tidy(own) end
  if xdg and xdg:sub(1, 1) == "/" then return tidy(xdg .. "/hexrex") end
  return (os.getenv("HOME") or "") .. "/.local/state/hexrex"
end

function M.setup(opts)
  if opts == nil then opts = {} end
  if type(opts) ~= "table" then error("hexrex: setup takes a table of options", 0) end
  if opts.key ~= nil and type(opts.key) ~= "string" then error("hexrex: key must be text, such as \"cmd+shift+t\"", 0) end
  local bin = path_option(opts, "bin")
  local state_dir = path_option(opts, "state_dir") or default_state_dir()

  local function browse(ctx)
    if ctx.server then return notice("HexRex works only in local sessions for now.") end
    local pane, window = look(must(rex.session.view{}), ctx.block_id)
    if pane then
      must(rex.session.focus_block{ block_id = pane })
      rex.client.queue("client.mode.exit") -- entering twice would need two exits
    else
      local program = bin or find_program()
      if not program or not readable(program) then return notice("The hexrex program wasn't found. Reinstall HexRex.") end
      must(rex.session.new_layer{ bounds = { 0.15, 0.12, 0.7, 0.76 }, focus = true, layout = rex.layout.block{
        flavor = SHELL, label = LABEL, options = {
          command = { program },
          env = { HEXREX_SESSION = ctx.session_id, HEXREX_CLIENT = ctx.client_id, HEXREX_WINDOW = window, HEXREX_STATE_DIR = state_dir },
          exit = { quick_exit_threshold_ms = 5000 }, -- leaves a startup error on screen
        } } })
    end
    rex.client.queue("client.mode.enter", { name = MODE })
  end

  -- Runs for every Enter while the mode is on, in every pane. Whatever happens, an Enter that
  -- doesn't save must reach the pane, so nothing here may raise an error.
  local function enter(ctx)
    if not ctx.server and save(state_dir, ctx.block_id) then return end
    rex.client.queue("pane.send_key", { key = "enter" })
    -- The mode outlives HexRex, so leave it once HexRex is gone.
    if ctx.server or find_pane() == false then rex.client.queue("client.mode.exit") end
  end

  -- The Esc that closes HexRex must also end the mode, which removes Rex's bar. Leave the mode
  -- first, while the pane that asks for it still exists.
  local function escape(ctx)
    local pane = not ctx.server and find_pane()
    local closes = pane and pane == ctx.block_id and not esc_goes_back(state_dir, pane)
    if ctx.server or pane == false or closes then rex.client.queue("client.mode.exit") end
    rex.client.queue("pane.send_key", { key = "escape" })
  end

  -- One action does everything, because Rex lists every action in the command palette. The keys
  -- of the mode pass their name. `args` isn't declared, so the palette has nothing to ask for.
  local keys = { enter = enter, escape = escape }
  rex.action{
    name = "hexrex", title = "HexRex: Browse Themes", category = "HexRex",
    description = "Browse terminal themes and preview them live.",
    keywords = "theme color scheme palette appearance dark light",
    repeats = true, -- for a held Enter in another pane
    run = function(ctx, args)
      return (keys[args and args.key or ""] or browse)(ctx)
    end,
  }

  rex.bind(MODE .. "/enter", "hexrex", { key = "enter" })
  rex.bind(MODE .. "/escape", "hexrex", { key = "escape" }) -- otherwise Esc would always leave the mode
  if opts.key then rex.bind(opts.key, "hexrex") end
end

return M
