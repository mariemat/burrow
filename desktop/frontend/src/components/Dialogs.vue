<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useModel } from '@/stores/model'
import { api } from '@/composables/useApp'
import { tilde } from '@/composables/fmt'

const baseName = (p: string) => p.replace(/\/+$/, '').split(/[\\/]/).pop() || p
const parentDir = (p: string) => p.replace(/\/+$/, '').replace(/[\\/][^\\/]*$/, '') || '/'
import type { AboutInfo, HooksInfo } from '@/types'

const m = useModel()
const dontAsk = ref(false)
const cwd = ref('')
const recents = ref<string[]>([])
const hooks = ref<HooksInfo | null>(null)
const about = ref<AboutInfo | null>(null)
const busy = ref(false)
const err = ref('')

const close = () => { m.dialog = null; err.value = '' }
const key = (e: KeyboardEvent) => { if (e.key === 'Escape' && m.dialog) { e.stopPropagation(); close() } }
onMounted(() => window.addEventListener('keydown', key, true))
onUnmounted(() => window.removeEventListener('keydown', key, true))

watch(() => m.dialog, async (d) => {
  dontAsk.value = false; err.value = ''
  if (d?.kind === 'newSession') { cwd.value = await api.defaultNewCwd(); recents.value = (await api.recentCwds()) ?? [] }
  if (d?.kind === 'hooks') hooks.value = await api.hooksInfo()
  if (d?.kind === 'about') about.value = await api.getAbout()
  if (d?.kind === 'cwdMissing') cwd.value = ''
})

async function choose() { const p = await api.pickDirectory(cwd.value); if (p) cwd.value = p }
async function doImport(id: string, dir = '') {
  const d = m.dialog; close()
  try { await api.performImport(id, dir, dontAsk.value && d?.kind === 'import' && !d.result.plan?.risky); m.requestFocus('terminal') } catch (e) { m.fail(e) }
}
async function doResumeIn(id: string) {
  close()
  try { await api.resumeIn(id, cwd.value); m.requestFocus('terminal') } catch (e) { m.fail(e) }
}
async function toggleHooks() {
  busy.value = true
  try { hooks.value?.installed ? await api.uninstallHooks() : await api.installHooks(); hooks.value = await api.hooksInfo() } catch (e) { err.value = String((e as Error)?.message ?? e) }
  busy.value = false
}
</script>

<template>
  <div v-if="m.dialog" class="scrim" @click.self="close">
    <div class="dlg" role="dialog">
      <!-- Destroy -->
      <template v-if="m.dialog.kind === 'destroy'">
        <h3 class="crit">Destroy “{{ m.dialog.plan.name }}”?</h3>
        <p>This session will be <b>lost forever</b>. Deleted: the transcript, its subagent and tool-result files, file history, todos, shell snapshots and its star.</p>
        <p v-if="m.dialog.plan.worktree">Its git worktree <span class="mono">{{ tilde(m.dialog.plan.worktree.path) }}</span> (branch <span class="mono">{{ m.dialog.plan.worktree.branch }}</span>) will be removed.</p>
        <p v-else-if="m.dialog.plan.keep" class="muted">Worktree <span class="mono">{{ tilde(m.dialog.plan.keep.path) }}</span> is kept: {{ m.dialog.plan.keep.reason }}.</p>
        <div v-if="m.dialog.plan.hasWork" class="work">
          <div class="muted">Unfinished work in the worktree ({{ m.dialog.plan.uncommitted }} uncommitted, {{ m.dialog.plan.commits }} unmerged commits):</div>
          <div v-for="(it, i) in m.dialog.plan.items" :key="i" class="mono">{{ it }}</div>
          <div v-if="m.dialog.plan.more > 0" class="muted">… {{ m.dialog.plan.more }} more</div>
        </div>
        <div class="btns">
          <button @click="close">Cancel</button>
          <button v-if="m.dialog.plan.hasWork && m.dialog.plan.worktree" @click="m.confirmDestroy(m.dialog.plan.sessionId, true)">Destroy, Keep Worktree</button>
          <button class="danger" @click="m.confirmDestroy(m.dialog.plan.sessionId, false)">Destroy</button>
        </div>
      </template>
      <!-- Import -->
      <template v-else-if="m.dialog.kind === 'import' && m.dialog.result.plan">
        <h3>Move “{{ m.dialog.result.plan.name }}” into Burrow?</h3>
        <p>{{ m.dialog.result.plan.confirmationText }}</p>
        <div v-if="!m.dialog.result.plan.cwdExists">
          <p class="crit">Its directory <span class="mono">{{ tilde(m.dialog.result.plan.cwd) }}</span> no longer exists.</p>
          <div class="row"><input v-model="cwd" class="grow" placeholder="Directory" /><button @click="choose">Choose…</button></div>
        </div>
        <label v-if="!m.dialog.result.plan.risky" class="chk"><input v-model="dontAsk" type="checkbox" /> Don't ask again</label>
        <div class="btns">
          <button @click="close">Cancel</button>
          <button :class="m.dialog.result.plan.risky ? 'danger' : 'primary'" :disabled="!m.dialog.result.plan.cwdExists && !cwd"
            @click="doImport(m.dialog.result.plan.sessionId, cwd)">{{ m.dialog.result.plan.risky ? 'Interrupt and Move' : 'Close and Reopen Here' }}</button>
        </div>
      </template>
      <!-- cwd missing -->
      <template v-else-if="m.dialog.kind === 'cwdMissing'">
        <h3>Directory is gone</h3>
        <p><span class="mono">{{ tilde(m.dialog.cwd) }}</span> no longer exists. Pick a directory to resume “{{ m.dialog.name }}” in.</p>
        <div class="row"><input v-model="cwd" class="grow" placeholder="Directory" /><button @click="choose">Choose…</button></div>
        <div class="btns"><button @click="close">Cancel</button><button class="primary" :disabled="!cwd" @click="doResumeIn(m.dialog.id)">Resume</button></div>
      </template>
      <!-- New session -->
      <template v-else-if="m.dialog.kind === 'newSession'">
        <h3>New Session</h3>
        <p class="muted">Start Claude in a directory.</p>
        <div class="row"><input v-model="cwd" class="grow" placeholder="Directory" @keydown.enter="m.newSessionIn(cwd)" /><button @click="choose">Other…</button></div>
        <div v-if="recents.length" class="recents">
          <div class="rlabel muted">Recent</div>
          <div v-for="r in recents" :key="r" class="ri" :class="{ sel: r === cwd }" :title="r" @click="cwd = r" @dblclick="m.newSessionIn(r)">
            <span class="rname">{{ baseName(r) }}</span><span class="rdir mono muted"><bdi>{{ tilde(parentDir(r)) }}</bdi></span>
          </div>
        </div>
        <div class="btns"><button @click="close">Cancel</button><button class="primary" :disabled="!cwd" @click="m.newSessionIn(cwd)">Start</button></div>
      </template>
      <!-- Hooks -->
      <template v-else-if="m.dialog.kind === 'hooks' && hooks">
        <h3>Claude Code Hooks</h3>
        <p>Burrow reads live session state from Claude Code hooks (working, needs approval, done). Hooks are {{ hooks.installed ? 'installed' : 'not installed' }}.</p>
        <p class="mono muted">{{ hooks.settingsFile }}</p>
        <p v-if="!hooks.binaryExists && !hooks.installed" class="crit">burrow-hook not found at <span class="mono">{{ hooks.hookBinary }}</span>. Build it next to the app (scripts/build.sh).</p>
        <p v-if="err" class="crit">{{ err }}</p>
        <div class="btns"><button @click="close">Close</button>
          <button :class="hooks.installed ? '' : 'primary'" :disabled="busy || (!hooks.installed && !hooks.binaryExists)" @click="toggleHooks">{{ hooks.installed ? 'Remove Hooks' : 'Install Hooks' }}</button></div>
      </template>
      <!-- About -->
      <template v-else-if="m.dialog.kind === 'about' && about">
        <img class="about-icon" :src="about.icon" alt="" />
        <h3>{{ about.name }} {{ about.version }}</h3>
        <p class="muted">{{ about.author }}</p>
        <p class="mono muted">log: {{ about.logFile }}<br />claude: {{ about.claudeDir }}<br />state: {{ about.stateDir }}</p>
        <div class="btns"><button class="primary" @click="close">OK</button></div>
      </template>
      <!-- Alert -->
      <template v-else-if="m.dialog.kind === 'alert'">
        <h3>{{ m.dialog.title }}</h3>
        <p>{{ m.dialog.message }}</p>
        <div class="btns"><button class="primary" @click="close">OK</button></div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.scrim { position: fixed; inset: 0; background: #0007; display: flex; align-items: center; justify-content: center; z-index: 100; }
.dlg { background: var(--panel); border: 1px solid var(--border); border-radius: 10px; padding: 16px 18px; width: 460px; max-width: 90vw; box-shadow: 0 10px 40px #000a; user-select: text; }
h3 { margin: 0 0 8px; font-size: 15px; }
.about-icon { display: block; width: 128px; height: 128px; margin: 0 auto 12px; }
h3.crit, .crit { color: var(--red); }
p { margin: 6px 0; line-height: 1.4; }
.btns { display: flex; gap: 8px; justify-content: flex-end; margin-top: 14px; }
.row { display: flex; gap: 6px; }
.grow { flex: 1; min-width: 0; }
.chk { display: flex; gap: 6px; align-items: center; margin-top: 8px; }
.work { background: #181818; border-radius: 6px; padding: 8px; margin-top: 8px; max-height: 180px; overflow: auto; }
.recents { margin-top: 10px; max-height: 180px; overflow-y: auto; overflow-x: hidden; }
.rlabel { font-size: 11px; text-transform: uppercase; letter-spacing: .04em; margin: 0 6px 4px; }
.ri { display: flex; align-items: baseline; gap: 8px; padding: 3px 6px; border-radius: 4px; white-space: nowrap; cursor: default; }
.ri:hover { background: var(--selected-bg); }
.ri.sel { background: var(--selected-bg); outline: 1px solid var(--selected-border); }
.rname { flex: none; max-width: 45%; overflow: hidden; text-overflow: ellipsis; }
/* rtl + <bdi>: long parents ellipsize on the left, keeping the part next to the folder name */
.rdir { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; direction: rtl; text-align: left; font-size: 11px; }
</style>
