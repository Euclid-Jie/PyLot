<template>
  <div class="settings-page">
    <div class="ui-page-header settings-header"><div><h2>设置</h2><p class="ui-page-subtitle">管理外观、运行环境和通知</p></div></div>

    <div class="section">
      <div class="section-title">外观</div>
      <div class="setting-row">
        <label>主题</label>
        <div class="toggle-group">
          <button :class="{ active: theme === 'dark' }" @click="setTheme('dark')">深色</button>
          <button :class="{ active: theme === 'light' }" @click="setTheme('light')">浅色</button>
        </div>
      </div>
      <div class="setting-row">
        <label>字体</label>
        <select v-model="font" @change="setFont(font)">
          <option :value="defaultFont">Windows UI（推荐）</option>
          <option value="system-ui, 'Microsoft YaHei UI', sans-serif">系统默认</option>
          <option value="'Microsoft YaHei UI', 'Microsoft YaHei', sans-serif">微软雅黑</option>
          <option value="'Segoe UI Variable', 'Segoe UI', 'Microsoft YaHei UI', sans-serif">Segoe UI</option>
          <option value="Consolas, 'Microsoft YaHei UI', monospace">Consolas</option>
          <option value="'Cascadia Mono', 'Cascadia Code', 'Microsoft YaHei UI', monospace">Cascadia Mono</option>
          <option value="'JetBrains Mono', 'Microsoft YaHei UI', monospace">JetBrains Mono</option>
          <option value="'Fira Code', 'Microsoft YaHei UI', monospace">Fira Code</option>
        </select>
      </div>
    </div>

    <div class="section">
      <div class="section-title">环境</div>
      <div class="setting-row">
        <label>全局 .env 文件</label>
        <div class="path-row">
          <input v-model="envPath" placeholder="选择 .env 文件路径" />
          <button class="ui-btn" @click="browseEnv"><UiIcon name="folder" />选择</button>
        </div>
      </div>
    </div>

    <div class="section">
      <div class="section-title">飞书通知</div>
      <div class="setting-row">
        <label>lark-cli 路径</label>
        <input class="full-input" v-model="larkCLI" placeholder="如 C:\...\lark-cli.cmd" />
      </div>
      <div class="setting-row">
        <label>Open ID</label>
        <input class="full-input" v-model="larkOpenID" placeholder="ou_xxxxxxxx" />
      </div>
      <div v-if="saveError" class="save-error">{{ saveError }}</div>
      <div class="settings-actions"><button class="ui-btn primary" :disabled="saving" @click="saveConfig"><UiIcon name="save" />{{ saving ? '保存中' : '保存设置' }}</button></div>
    </div>

    <div class="section">
      <div class="section-title">AI 接入（CLI）</div>
      <div class="setting-row">
        <label>本地 API</label>
        <div class="toggle-group">
          <button :class="{ active: apiEnabled }" @click="apiEnabled = true">启用</button>
          <button :class="{ active: !apiEnabled }" @click="apiEnabled = false">关闭</button>
        </div>
        <span class="api-state" :class="{ on: apiRunning }">{{ apiRunning ? `运行中 · 127.0.0.1:${apiActivePort}` : '未运行' }}</span>
      </div>
      <div class="setting-row">
        <label>监听端口</label>
        <input class="full-input api-port" v-model="apiPort" inputmode="numeric" placeholder="17321（0 = 自动分配）" />
        <span class="api-hint-inline">仅绑定 127.0.0.1</span>
      </div>
      <div class="setting-row">
        <label>删除权限</label>
        <div class="toggle-group">
          <button :class="{ active: apiAdmin }" @click="apiAdmin = true">允许</button>
          <button :class="{ active: !apiAdmin }" @click="apiAdmin = false">禁止</button>
        </div>
        <span class="api-hint-inline">{{ apiAdmin ? 'Token 可删除脚本 / 工作流 / 定时' : 'Token 仅可读取、修改、运行' }}</span>
      </div>
      <div class="setting-row">
        <label>Token</label>
        <div class="path-row">
          <input class="full-input token-input" :value="apiToken || '（启用后自动生成）'" readonly />
          <button class="ui-btn" :disabled="!apiToken" @click="copyToken">复制</button>
          <button class="ui-btn" :disabled="!apiToken || rotating" @click="regenerateToken">{{ rotating ? '重置中' : '重置' }}</button>
        </div>
      </div>
      <div class="api-hint">CLI：<code>pylot-cli health</code>。Token 写入 <code>%LOCALAPPDATA%\PyLot\api_token</code>，请求需携带 <code>Authorization: Bearer &lt;Token&gt;</code>。</div>
      <div v-if="apiError" class="save-error">{{ apiError }}</div>
      <div class="settings-actions"><button class="ui-btn primary" :disabled="apiSaving" @click="saveAPI"><UiIcon name="save" />{{ apiSaving ? '保存中' : '保存接入设置' }}</button></div>
    </div>
    <div v-if="toast" class="ui-toast">{{ toast }}</div>
  </div>
</template>

<script setup>
import { nextTick, ref, onMounted, watch } from 'vue'
import { GetGlobalConfig, SaveGlobalConfig, OpenFileDialog, GetAPIConfig, UpdateAPIConfig, RegenerateAPIToken } from '../../wailsjs/go/main/App.js'
import UiIcon from './UiIcon.vue'
import { useMainStore } from '../stores/main.js'
import { DEFAULT_FONT, resolveFont } from '../utils/font.js'

const store = useMainStore()
const envPath = ref('')
const larkCLI = ref('')
const larkOpenID = ref('')
const theme = ref(localStorage.getItem('theme') || 'dark')
const defaultFont = DEFAULT_FONT
const font = ref(resolveFont())
const toast = ref('')
const saving = ref(false)
const saveError = ref('')
const apiEnabled = ref(false)
const apiPort = ref('17321')
const apiAdmin = ref(false)
const apiToken = ref('')
const apiRunning = ref(false)
const apiActivePort = ref(0)
const apiSaving = ref(false)
const apiError = ref('')
const rotating = ref(false)
let hydrating = true

function errorMessage(error) {
  return String(error?.message || error || '操作失败').replace(/^Error:\s*/i, '')
}

function showToast(message, duration = 1800) {
  toast.value = message
  setTimeout(() => { if (toast.value === message) toast.value = '' }, duration)
}

function applyAPIConfig(cfg) {
  apiEnabled.value = !!cfg?.enabled
  apiPort.value = String(cfg?.port ?? 17321)
  apiAdmin.value = !!cfg?.admin
  apiToken.value = cfg?.token || ''
  apiRunning.value = !!cfg?.running
  apiActivePort.value = cfg?.activePort || 0
}

onMounted(async () => {
  const cfg = await GetGlobalConfig()
  envPath.value = cfg.envFilePath || ''
  larkCLI.value = cfg.larkCliPath || ''
  larkOpenID.value = cfg.larkOpenId || ''
  try {
    applyAPIConfig(await GetAPIConfig())
  } catch (error) {
    apiError.value = errorMessage(error)
  }
  await nextTick()
  hydrating = false
  store.clearDirty()
})

watch([envPath, larkCLI, larkOpenID], () => {
  if (!hydrating) store.markDirty()
})

function setTheme(t) {
  theme.value = t
  localStorage.setItem('theme', t)
  document.documentElement.setAttribute('data-theme', t)
}

function setFont(f) {
  localStorage.setItem('font', f)
  document.documentElement.style.setProperty('--font', f)
}

async function browseEnv() {
  const p = await OpenFileDialog('选择 .env 文件')
  if (p) envPath.value = p
}

async function saveConfig() {
  if (saving.value) return
  saving.value = true
  saveError.value = ''
  try {
    await SaveGlobalConfig({ envFilePath: envPath.value, larkCliPath: larkCLI.value, larkOpenId: larkOpenID.value })
    store.clearDirty()
    showToast('设置已保存')
  } catch (error) {
    saveError.value = errorMessage(error)
  } finally {
    saving.value = false
  }
}

async function saveAPI() {
  if (apiSaving.value) return
  const port = Number(String(apiPort.value).trim() === '' ? 0 : String(apiPort.value).trim())
  if (!Number.isInteger(port) || port < 0 || port > 65535) {
    apiError.value = '端口必须是 0-65535 的整数（0 表示自动分配）'
    return
  }
  apiSaving.value = true
  apiError.value = ''
  try {
    applyAPIConfig(await UpdateAPIConfig(apiEnabled.value, port, apiAdmin.value))
    showToast('接入设置已保存')
  } catch (error) {
    apiError.value = errorMessage(error)
    try { applyAPIConfig(await GetAPIConfig()) } catch { /* ignore */ }
  } finally {
    apiSaving.value = false
  }
}

async function regenerateToken() {
  if (rotating.value) return
  rotating.value = true
  apiError.value = ''
  try {
    applyAPIConfig(await RegenerateAPIToken())
    showToast('Token 已重置，旧 Token 立即失效', 2400)
  } catch (error) {
    apiError.value = errorMessage(error)
  } finally {
    rotating.value = false
  }
}

async function copyToken() {
  if (!apiToken.value) return
  try {
    await navigator.clipboard.writeText(apiToken.value)
    showToast('Token 已复制')
  } catch {
    showToast('复制失败，请手动选择复制', 2400)
  }
}
</script>

<style scoped>
.settings-page { width: min(720px, 100%); padding: 0; }
.settings-header { margin-bottom: 4px; }
.section { padding: 22px 0; border-bottom: 1px solid var(--border); }
.section-title { margin-bottom: 16px; color: var(--text); font-size: var(--type-section-title); font-weight: var(--weight-semibold); }
.setting-row { display: flex; align-items: center; gap: 14px; margin-bottom: 14px; }
.setting-row:last-child { margin-bottom: 0; }
.setting-row label { width: 110px; color: var(--text-dim); flex-shrink: 0; font-size: var(--type-body); font-weight: var(--weight-regular); }
.toggle-group { display: flex; border: 1px solid var(--border); border-radius: var(--radius); overflow: hidden; }
.toggle-group button { padding: 6px 18px; background: transparent; border: none; color: var(--text-muted); font-size: var(--type-body); font-weight: var(--weight-medium); transition: background .12s, color .12s; }
.toggle-group button.active { background: var(--accent); color: #fff; }
.toggle-group button:hover:not(.active) { background: var(--surface2); color: var(--text); }
select { padding: 7px 10px; background: var(--input-bg); border: 1px solid var(--border); color: var(--text); border-radius: var(--radius); font-size: var(--type-body); transition: border-color .12s; }
select:focus { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-dim); }
.path-row { display: flex; gap: 8px; flex: 1; }
.path-row input { flex: 1; padding: 7px 10px; background: var(--input-bg); border: 1px solid var(--border); color: var(--text); border-radius: var(--radius); font-size: var(--type-body); transition: border-color .12s; }
.path-row input:focus { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-dim); }
.path-row button { flex-shrink: 0; }
.btn-save { padding: 6px 18px; background: var(--accent); color: #fff; border: 1px solid var(--accent); border-radius: var(--radius); font-size: var(--type-section-title); font-weight: var(--weight-medium); margin-top: 6px; transition: background .12s; }
.btn-save:hover { background: var(--accent-hover); border-color: var(--accent-hover); }
.full-input { flex: 1; padding: 7px 10px; background: var(--input-bg); border: 1px solid var(--border); color: var(--text); border-radius: var(--radius); font-size: var(--type-body); transition: border-color .12s; }
.full-input:focus { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-dim); }
.settings-actions { display: flex; justify-content: flex-end; margin-top: 18px; }
.save-error { margin-top: 14px; padding: 8px 10px; border: 1px solid rgba(248, 81, 73, .28); border-radius: var(--radius); background: var(--red-dim); color: var(--red); font-size: var(--type-label); }
.api-state { padding: 3px 9px; border: 1px solid var(--border); border-radius: 999px; color: var(--text-muted); font-size: var(--type-label); }
.api-state.on { border-color: rgba(63, 185, 80, .4); color: var(--green, #3fb950); }
.api-port { flex: 0 0 180px; }
.token-input { font-family: Consolas, 'Cascadia Mono', monospace; font-size: var(--type-label); }
.api-hint { margin: 4px 0 0 124px; color: var(--text-muted); font-size: var(--type-label); line-height: 1.6; }
.api-hint code { padding: 1px 5px; border: 1px solid var(--border); border-radius: 4px; background: var(--surface2); font-family: Consolas, 'Cascadia Mono', monospace; }
.api-hint-inline { color: var(--text-muted); font-size: var(--type-label); }
@media (max-width: 720px) { .api-hint { margin-left: 0; } .api-port { flex: 1; } }
@media (max-width: 720px) { .setting-row { align-items: flex-start; flex-direction: column; gap: 7px; } .setting-row label { width: auto; } .path-row, .full-input { width: 100%; } }
</style>
