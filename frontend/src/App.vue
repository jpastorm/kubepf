<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import { Backend } from './lib/wailsBridge.js'

/* -------------------------
   STATE
------------------------- */
const namespaces = ref(['qa-fifmx'])
const showNamespaceModal = ref(false)
const newNamespace = ref('')

const pods = ref([])
const filteredPods = ref([])
const selectedNamespace = ref('')
const selectedPod = ref('')
const searchQuery = ref('')

const localPort = ref('')
const remotePort = ref('8080')

const activePortForwards = ref([])
const isRefreshing = ref(false)
const quickPorts = [3000, 4200, 5173, 5174, 8000, 8001, 8080, 8081, 9000, 9001]

const namespaceGroups = ref([])
const showGroupModal = ref(false)
const groupName = ref('')
const selectedNamespacesForGroup = ref([])
const editingGroup = ref(null)

/* ✅ ahora arranca en 'namespace' */
const viewMode = ref('namespace')
const selectedGroup = ref(null)

const bridgeUp = ref(true)

/* Loading pods */
const podsLoading = ref(false)
const podsError = ref('')
let podsRetryAbort = { aborted: false }

/* Explorar dentro de grupos */
const groupBrowseNamespace = ref('')
const groupBrowseQuery = ref('')
const groupBrowsePods = ref([])
const groupBrowseLoading = ref(false)

/* Debug visor */
const lastAddError = ref('')

/* -------------------------
   COMPUTED
------------------------- */
const canStartPortForward = computed(() =>
  !!(selectedNamespace.value && selectedPod.value && remotePort.value && bridgeUp.value && !podsLoading.value)
)

const usedLocalPorts = computed(() =>
  new Set((activePortForwards.value || [])
    .map(p => Number(p.localPort))
    .filter(Boolean))
)

/* Sugeridos: 8081..8085, luego otros */
const nextFreeLocalPort = computed(() => {
  const preferred = [8081, 8082, 8083, 8084, 8085]
  const fallback = [3000, 4200, 5173, 5174, 8000, 8001, 8080, 8086, 8087, 9000, 9001, 49152, 5175, 5500, 7000, 7777, 8888, 10080]
  const used = usedLocalPorts.value
  for (const p of preferred) if (!used.has(p)) return p
  for (const p of fallback) if (!used.has(p)) return p
  for (let p = 20000; p <= 65535; p++) if (!used.has(p)) return p
  return 8081
})

/* -------------------------
   HELPERS
------------------------- */
const safeMsg = (error) => {
  if (!error) return 'Error desconocido'
  if (typeof error === 'string') return error
  if (error.message) return error.message
  try { return JSON.stringify(error) } catch { return String(error) }
}

const detectBridge = () => {
  bridgeUp.value = !!(window && window.go && window.go.main && window.go.main.App)
}

/* Mini toasts */
const toasts = ref([])
const beep = () => {
  try {
    const ctx = new AudioContext()
    const o = ctx.createOscillator()
    const g = ctx.createGain()
    o.type = 'square'; o.frequency.value = 720
    g.gain.value = 0.02
    o.connect(g); g.connect(ctx.destination)
    o.start()
    setTimeout(() => { o.stop(); ctx.close() }, 90)
  } catch (_) {}
}
const toast = (msg, type = 'info') => {
  const id = Math.random().toString(36).slice(2)
  toasts.value.push({ id, msg, type })
  if (type === 'error') beep()
  setTimeout(() => { toasts.value = toasts.value.filter(t => t.id !== id) }, 3000)
}

/* -------------------------
   BACKEND
------------------------- */
const loadNamespaces = async () => {
  try {
    const ns = await Backend.GetNamespaces()
    namespaces.value = ns && ns.length > 0 ? ns : ['qa-fifmx']
    if (!selectedNamespace.value && namespaces.value.length) {
      selectedNamespace.value = namespaces.value[0]
    }
    if (!groupBrowseNamespace.value && namespaces.value.length) {
      groupBrowseNamespace.value = namespaces.value[0]
    }
  } catch (error) {
    bridgeUp.value = false
    namespaces.value = ['qa-fifmx']
    toast('Backend no disponible. Abre con "wails dev" o binario.', 'error')
  }
}

const addNamespace = async () => {
  const ns = newNamespace.value.trim()
  if (!ns) return
  try {
    await Backend.AddNamespace(ns)
    await loadNamespaces()
    newNamespace.value = ''
  } catch (error) {
    toast('Error al agregar namespace: ' + safeMsg(error), 'error')
  }
}

const removeNamespace = async (namespace) => {
  if (namespace === 'qa-fifmx') return
  try {
    await Backend.RemoveNamespace(namespace)
    await loadNamespaces()
    if (selectedNamespace.value === namespace) {
      selectedNamespace.value = ''
      pods.value = []
      filteredPods.value = []
      selectedPod.value = ''
    }
  } catch (error) {
    toast('Error al eliminar namespace: ' + safeMsg(error), 'error')
  }
}

/* -------------------------
   PODS (Namespace tab)
------------------------- */
const loadPodsOnce = async (ns) => {
  const p = await Backend.GetPods(ns)
  pods.value = p || []
  filteredPods.value = pods.value
  selectedPod.value = ''
  searchQuery.value = ''
}

const loadPodsWithRetry = async (ns, { timeoutMs = 30000, intervalMs = 1000 } = {}) => {
  podsLoading.value = true
  podsError.value = ''
  const start = Date.now()
  const token = { aborted: false }
  podsRetryAbort = token

  while (!token.aborted) {
    try {
      await loadPodsOnce(ns)
      podsLoading.value = false
      return
    } catch (_) {
      if (Date.now() - start >= timeoutMs) {
        podsLoading.value = false
        podsError.value = `No se pudo cargar pods del namespace "${ns}" después de 30s.`
        toast(podsError.value, 'error')
        return
      }
      await new Promise(r => setTimeout(r, intervalMs))
    }
  }
  podsLoading.value = false
}

const loadPods = async () => {
  if (!selectedNamespace.value || !bridgeUp.value) return
  podsRetryAbort.aborted = true
  await loadPodsWithRetry(selectedNamespace.value)
}

const searchPodsFunc = async () => {
  if (!selectedNamespace.value || !bridgeUp.value) return
  try {
    const p = await Backend.SearchPods(selectedNamespace.value, searchQuery.value)
    filteredPods.value = p || []
  } catch (error) {
    toast('Error al buscar pods: ' + safeMsg(error), 'error')
  }
}

/* -------------------------
   PORT-FORWARD (Namespace tab)
------------------------- */
const ensureString = (v) => (v == null ? '' : String(v))

const startPortForwardFunc = async () => {
  if (!canStartPortForward.value) return
  const lp = ensureString(localPort.value || nextFreeLocalPort.value)
  const rp = ensureString(remotePort.value || 8080)
  try {
    await Backend.StartPortForward(ensureString(selectedNamespace.value), ensureString(selectedPod.value), lp, rp)
    await refreshPortForwards()
  } catch (error) {
    toast('Error al iniciar port forward: ' + safeMsg(error), 'error')
  }
}

const stopPortForwardFunc = async (id) => {
  try {
    await Backend.StopPortForward(id)
    await refreshPortForwards()
  } catch (error) {
    toast('Error al detener port forward: ' + safeMsg(error), 'error')
  }
}

const refreshPortForwards = async () => {
  isRefreshing.value = true
  try {
    const forwards = await Backend.GetPortForwards()
    activePortForwards.value = forwards || []
  } catch (error) {
    console.error('Error refreshing port forwards:', error)
  } finally {
    setTimeout(() => (isRefreshing.value = false), 240)
  }
}

/* -------------------------
   GROUPS
------------------------- */
const loadGroups = async () => {
  try {
    const groups = await Backend.GetNamespaceGroups()
    namespaceGroups.value = groups || []
    if (selectedGroup.value) {
      const again = namespaceGroups.value.find(g => g.id === selectedGroup.value.id)
      if (again) selectedGroup.value = again
    }
  } catch (error) {
    toast('Error al cargar grupos: ' + safeMsg(error), 'error')
  }
}

const openGroupModal = (group = null) => {
  if (group) {
    editingGroup.value = group
    groupName.value = group.name
    selectedNamespacesForGroup.value = [...group.namespaces]
  } else {
    editingGroup.value = null
    groupName.value = ''
    selectedNamespacesForGroup.value = []
  }
  showGroupModal.value = true
}

const closeGroupModal = () => {
  showGroupModal.value = false
  editingGroup.value = null
  groupName.value = ''
  selectedNamespacesForGroup.value = []
}

const toggleNamespaceForGroup = (ns) => {
  const idx = selectedNamespacesForGroup.value.indexOf(ns)
  if (idx > -1) selectedNamespacesForGroup.value.splice(idx, 1)
  else selectedNamespacesForGroup.value.push(ns)
}

const saveGroup = async () => {
  if (!groupName.value || selectedNamespacesForGroup.value.length === 0) {
    toast('Debes ingresar un nombre y seleccionar al menos un namespace', 'error')
    return
  }
  try {
    const plain = Array.from(selectedNamespacesForGroup.value)
    if (editingGroup.value) {
      await Backend.UpdateNamespaceGroup(editingGroup.value.id, groupName.value, plain)
      toast('Grupo actualizado ✔')
    } else {
      await Backend.CreateNamespaceGroup(groupName.value, plain)
      toast('Grupo creado ✔')
    }
    await loadGroups()
    closeGroupModal()
  } catch (error) {
    toast('Error al guardar el grupo: ' + safeMsg(error), 'error')
  }
}

const deleteGroup = async (id) => {
  if (!confirm('Esto eliminará el grupo y todas sus referencias.\n¿Deseas continuar?')) return
  try {
    await Backend.DeleteNamespaceGroup(id)
    await loadGroups()
    if (selectedGroup.value && selectedGroup.value.id === id) selectedGroup.value = null
    toast('Grupo eliminado ✔')
  } catch (error) {
    toast('Error al eliminar el grupo: ' + safeMsg(error), 'error')
  }
}

const loadPodsFromGroup = async (group) => {
  selectedGroup.value = group
  viewMode.value = 'group'
}

const addBrowseItemToGroup = async (podName) => {
  lastAddError.value = ''
  if (!selectedGroup.value) { toast('Elige un grupo a la izquierda primero', 'error'); return }
  if (!groupBrowseNamespace.value) { toast('Selecciona un namespace para ese pod', 'error'); return }

  const payload = { namespace: String(groupBrowseNamespace.value), podName: String(podName), localPort: '', remotePort: '' }
  try {
    await Backend.AddPodToGroup(selectedGroup.value.id, payload)
  } catch (e) {
    lastAddError.value = `AddBrowse falló: ${safeMsg(e)}`
    toast('No se pudo agregar: ' + lastAddError.value, 'error')
    return
  }
  await loadGroups()
  toast('Pod agregado al grupo (autopuertos) ✔')
}

const removeGroupPod = async (p) => {
  if (!selectedGroup.value) return
  try {
    await Backend.RemovePodFromGroup(
      selectedGroup.value.id,
      String(p.namespace),
      String(p.podName),
      String(p.localPort || ''),
      String(p.remotePort || '')
    )
    await loadGroups()
  } catch (e) {
    toast('No se pudo quitar: ' + safeMsg(e), 'error')
  }
}

/* ✅ usa el nuevo método del bridge */
const updateGroupPodPorts = async (p) => {
  if (!selectedGroup.value) return
  const lp = String(p.localPort || '')
  const rp = String(p.remotePort || '')
  if (!lp || !rp) { toast('Completa Local y Remoto', 'error'); return }
  try {
    await Backend.UpdateGroupPodPorts(selectedGroup.value.id, String(p.namespace), String(p.podName), lp, rp)
    await loadGroups()
    toast('Puertos actualizados ✔')
  } catch (e) {
    toast('No se pudo actualizar puertos: ' + safeMsg(e), 'error')
  }
}

const clearGroupPods = async () => {
  if (!selectedGroup.value) return
  if (!confirm('¿Vaciar todos los pods guardados en este grupo?')) return
  try {
    await Backend.ClearGroupPods(selectedGroup.value.id)
    await loadGroups()
  } catch (e) {
    toast('No se pudo vaciar: ' + safeMsg(e), 'error')
  }
}

const startGroupPF = async () => {
  if (!selectedGroup.value) { toast('Selecciona un grupo primero', 'error'); return }
  try {
    await Backend.StartGroupPortForwards(selectedGroup.value.id)
    await refreshPortForwards()
    toast('PFs iniciados ✔')
  } catch (e) {
    toast('No se pudo iniciar: ' + safeMsg(e), 'error')
  }
}

const loadGroupBrowsePods = async () => {
  if (!groupBrowseNamespace.value) { toast('Selecciona un namespace para explorar.', 'error'); return }
  groupBrowseLoading.value = true
  try {
    const q = (groupBrowseQuery.value || '').trim()
    const p = q ? await Backend.SearchPods(groupBrowseNamespace.value, q)
                : await Backend.GetPods(groupBrowseNamespace.value)
    groupBrowsePods.value = p || []
  } catch (e) {
    toast('No se pudieron cargar pods: ' + safeMsg(e), 'error')
  } finally {
    groupBrowseLoading.value = false
  }
}

const toggleGroup = async (group) => {
  // cerrar si está abierto
  if (selectedGroup.value && selectedGroup.value.id === group.id) {
    selectedGroup.value = null
    return
  }

  // refrescar lista de grupos (por si cambió algo en DB)
  try {
    const groups = await Backend.GetNamespaceGroups()
    namespaceGroups.value = groups || []
    // busca el que abriste y úsalo como selected
    const again = namespaceGroups.value.find(g => g.id === group.id)
    selectedGroup.value = again || group
    viewMode.value = 'group'
  } catch (e) {
    toast('No se pudieron recargar grupos: ' + safeMsg(e), 'error')
    // fallback: abrir con el objeto que ya teníamos
    selectedGroup.value = group
    viewMode.value = 'group'
  }
}

/* -------------------------
   LIFECYCLE & WATCHERS
------------------------- */
watch(selectedNamespace, async (ns) => { if (!ns) return; await loadPods() })

onMounted(async () => {
  detectBridge()
  if (bridgeUp.value) {
    try { await Backend.Ping() } catch (_) { bridgeUp.value = false }
    await loadNamespaces()
    await loadGroups()
    await loadPods()             // ✅ carga inicial de pods del namespace seleccionado
    await refreshPortForwards()
    setInterval(() => refreshPortForwards(), 3000)
  }
})
</script>

<template>
  <div class="dark min-h-screen flex flex-col text-slate-100 bg-[#0a1220] bg-[radial-gradient(1200px_600px_at_-10%_-20%,rgba(56,189,248,0.10),transparent_40%),radial-gradient(900px_500px_at_120%_10%,rgba(59,130,246,0.10),transparent_50%)]">
    <!-- Top bar -->
    <header class="sticky top-0 z-40 border-b border-white/10 bg-[#0b1424]/80 backdrop-blur">
      <div class="px-4 lg:px-6 py-3 flex items-center justify-between">
        <div class="flex items-center gap-3">
          <div class="w-8 h-8 grid place-items-center rounded-lg border border-white/15 bg-white/5 text-sky-300 shadow-sm">◇</div>
          <div>
            <div class="font-extrabold tracking-tight text-sky-100">KubePF</div>
            <div class="text-[11px] uppercase tracking-wider text-slate-400">Port Forward Console</div>
          </div>
        </div>

        <!-- Manager de namespaces siempre visible -->
        <div class="flex items-center gap-2">
          <button @click="showNamespaceModal = true"
                  class="hidden sm:inline-flex items-center gap-2 px-3 py-2 rounded-md border border-white/10 bg-white/5 hover:bg-white/10 text-slate-100 text-sm font-semibold">
            <span>⚙</span> Namespaces
          </button>
        </div>
      </div>
    </header>

    <!-- Main -->
    <div class="flex-1 overflow-hidden">
      <div class="h-full p-4 lg:p-6 grid grid-cols-1 lg:grid-cols-[1fr_2fr] gap-4 lg:gap-6">
        <!-- Left -->
        <section class="overflow-y-auto">
          <div class="relative z-0 isolate rounded-2xl border border-white/10 bg-white/[0.04] shadow-[0_10px_30px_rgba(0,0,0,0.35)] p-4 lg:p-5">

            <!-- overlay de carga cuando refrescan pods -->
            <div v-if="podsLoading" class="absolute inset-0 rounded-2xl bg-black/20 grid place-items-center">
              <div class="w-6 h-6 border-2 border-white/20 border-t-sky-400 rounded-full animate-spin"></div>
            </div>

            <div class="flex items-center justify-between">
              <h2 class="text-sky-200 font-semibold text-sm uppercase tracking-wide">Gestión</h2>
            </div>

            <!-- Tabs -->
            <nav class="relative z-10 mt-3 inline-flex rounded-xl border border-white/10 bg-white/5 p-1">
              <button @click="viewMode = 'namespace'"
                      :class="[ 'px-4 py-2 rounded-lg text-sm font-medium transition',
                        viewMode === 'namespace' ? 'bg-sky-500/15 text-sky-200 border border-sky-400/30 shadow-[0_0_0_3px_rgba(56,189,248,.12)]'
                                                 : 'text-slate-300 hover:bg-white/5' ]">
                Namespace
              </button>
              <button @click="viewMode = 'group'"
                      :class="[ 'px-4 py-2 rounded-lg text-sm font-medium transition',
                        viewMode === 'group' ? 'bg-sky-500/15 text-sky-200 border border-sky-400/30 shadow-[0_0_0_3px_rgba(56,189,248,.12)]'
                                             : 'text-slate-300 hover:bg-white/5' ]">
                Grupos
              </button>
            </nav>

            <!-- Namespace mode -->
            <div v-if="viewMode === 'namespace'" class="space-y-4 mt-4">
              <div>
                <label class="text-[12px] uppercase tracking-wider text-slate-400">Namespace</label>
                <div class="flex gap-2 mt-1">
                  <select v-model="selectedNamespace" @change="loadPods" :disabled="!bridgeUp"
                          class="flex-1 px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 focus:outline-none focus:ring-4 focus:ring-sky-400/20">
                    <option v-for="ns in namespaces" :key="ns" :value="ns">{{ ns }}</option>
                  </select>
                  <button @click="showNamespaceModal = true" class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-slate-100 text-sm font-semibold">⚙</button>
                  <button @click="loadPods"
                          class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-slate-100 text-sm font-semibold">
                    ⟳ Refrescar
                  </button>
                </div>
                <p v-if="podsError" class="text-rose-400 mt-1 text-sm">{{ podsError }}</p>
              </div>

              <div v-if="selectedNamespace && !podsLoading">
                <label class="text-[12px] uppercase tracking-wider text-slate-400">Buscar Pod</label>
                <input v-model="searchQuery" @input="searchPodsFunc" placeholder="Escribe para filtrar…"
                       class="mt-1 w-full px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 placeholder:text-slate-400 focus:outline-none focus:ring-4 focus:ring-sky-400/20">
              </div>

              <div v-if="filteredPods.length > 0 && !podsLoading" class="space-y-2">
                <div class="flex items-center justify-between">
                  <label class="text-[12px] uppercase tracking-wider text-slate-400">Pods ({{ filteredPods.length }})</label>
                </div>
                <div class="rounded-xl border border-white/10 overflow-auto max-h-72 divide-y divide-white/5">
                  <div
                    v-for="pod in filteredPods"
                    :key="pod.name"
                    @click="selectedPod = pod.name"
                    :class="[ 'flex items-center gap-3 px-3 py-2 cursor-pointer transition',
                              selectedPod === pod.name ? 'bg-sky-500/10 border-l-4 border-sky-400' : 'hover:bg-white/5' ]"
                    :title="pod.name"
                  >
                    <div class="font-mono text-sm truncate flex-1">{{ pod.name }}</div>
                    <span :class="[
                      'inline-flex items-center px-2 py-0.5 rounded-full text-xs border',
                      pod.status === 'Running'
                        ? 'bg-emerald-500/10 text-emerald-300 border-emerald-400/30'
                        : 'bg-amber-500/10 text-amber-300 border-amber-400/30'
                    ]">{{ pod.status }}</span>
                  </div>
                </div>
              </div>

              <div v-if="selectedPod && !podsLoading" class="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label class="text-[12px] uppercase tracking-wider text-slate-400">Puerto Local</label>
                  <div class="mt-1 flex gap-2">
                    <input type="number" v-model="localPort" :placeholder="String(nextFreeLocalPort)"
                           class="flex-1 px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 focus:outline-none focus:ring-4 focus:ring-sky-400/20">
                    <button class="px-3 py-2 rounded-full border border-white/10 bg-white/5 hover:bg-white/10 text-sm"
                            @click="localPort = String(nextFreeLocalPort)">Sugerido: {{ nextFreeLocalPort }}</button>
                  </div>
                </div>
                <div>
                  <label class="text-[12px] uppercase tracking-wider text-slate-400">Puerto Remoto</label>
                  <input type="number" v-model="remotePort" placeholder="8080"
                         class="mt-1 w-full px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 focus:outline-none focus:ring-4 focus:ring-sky-400/20">
                </div>
              </div>

              <button @click="startPortForwardFunc" :disabled="!canStartPortForward"
                      class="w-full inline-flex items-center justify-center px-4 py-2.5 rounded-lg text-slate-900 font-semibold bg-sky-300 hover:bg-sky-200 disabled:opacity-50 disabled:cursor-not-allowed">
                ▶ Iniciar Port-Forward
              </button>
            </div>

            <!-- Group mode -->
            <div v-else class="space-y-4 mt-4">
              <div class="flex items-center justify-between">
                <h3 class="text-sky-200 font-medium">Grupos</h3>
                <div class="flex items-center gap-2">
                  <button @click="openGroupModal()"
                          class="inline-flex items-center px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-slate-100 text-sm font-semibold">
                    ＋ Nuevo
                  </button>
                </div>
              </div>

              <div class="rounded-xl border border-white/10 overflow-auto max-h-56 divide-y divide-white/5">
               <div v-for="group in namespaceGroups"
  :key="group.id"
  @click="toggleGroup(group)"
  :class="[
    'flex items-center gap-3 px-3 py-2 cursor-pointer transition',
    selectedGroup && selectedGroup.id === group.id ? 'bg-sky-500/10 border-l-4 border-sky-400' : 'hover:bg-white/5'
  ]"
  :title="group.name"
>
                  <div class="min-w-0">
                    <div class="truncate font-medium text-slate-100">{{ group.name }}</div>
                    <div class="text-xs text-slate-400">{{ group.namespaces.length }} ns · {{ group.pods.length }} pods</div>
                  </div>
                  <div class="ml-auto flex items-center gap-2">
                    <button @click.stop="openGroupModal(group)"
                            class="px-3 py-1.5 rounded-full text-xs border border-white/10 bg-white/5 hover:bg-white/10">Editar</button>
                    <button @click.stop="deleteGroup(group.id)"
                            class="px-3 py-1.5 rounded-full text-xs border border-rose-400/30 text-rose-300 bg-rose-500/10 hover:bg-rose-500/20">Eliminar</button>
                  </div>
                </div>
                <div v-if="namespaceGroups.length === 0" class="p-3 text-sm text-slate-400">Sin grupos</div>
              </div>

              <div v-if="selectedGroup" class="rounded-2xl border border-white/10 bg-white/[0.03] p-4 space-y-4">
                <div class="flex items-center justify-between">
                  <h3 class="font-semibold text-slate-100 truncate" :title="selectedGroup.name">Grupo “{{ selectedGroup.name }}”</h3>
                  <div class="flex items-center gap-2">
                    <button @click="startGroupPF" class="px-3 py-2 rounded-lg bg-emerald-500/90 hover:bg-emerald-400 text-slate-900 text-sm font-semibold">🚀 Iniciar</button>
                    <button @click="clearGroupPods" class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-sm">🧹 Vaciar</button>
                  </div>
                </div>

                <div v-if="selectedGroup.pods.length === 0" class="text-sm text-slate-400">No hay pods guardados</div>

                <!-- Lista de pods con edición de puertos -->
                <div v-else class="rounded-xl border border-white/10 overflow-auto max-h-64 divide-y divide-white/5 bg-white/5">
                  <div v-for="p in selectedGroup.pods" :key="p.namespace + p.podName" class="flex items-center gap-3 px-3 py-2">
                    <div class="min-w-0 flex-1">
                      <div class="font-mono text-sm truncate text-slate-100">{{ p.podName }}</div>
                      <div class="text-xs text-slate-400">{{ p.namespace }}</div>
                      <div class="mt-1 grid grid-cols-2 gap-2">
                        <input type="number" v-model="p.localPort" placeholder="local (auto si vacío)"
                               class="px-3 py-1.5 rounded-lg border border-white/10 bg-white/5 text-slate-100">
                        <input type="number" v-model="p.remotePort" placeholder="remoto (auto si vacío)"
                               class="px-3 py-1.5 rounded-lg border border-white/10 bg-white/5 text-slate-100">
                      </div>
                    </div>
                    <div class="flex flex-col gap-1">
                      <button @click="updateGroupPodPorts(p)" class="px-3 py-1.5 rounded-full text-xs border border-emerald-400/30 text-emerald-300 bg-emerald-500/10 hover:bg-emerald-500/20">Guardar</button>
                      <button @click="removeGroupPod(p)" class="px-3 py-1.5 rounded-full text-xs border border-rose-400/30 text-rose-300 bg-rose-500/10 hover:bg-rose-500/20">Quitar</button>
                    </div>
                  </div>
                </div>

                <!-- Explorar + agregar -->
                <div class="my-2 border-t border-white/10"></div>
                <div class="flex items-center justify-between">
                  <div class="text-[12px] uppercase tracking-wider text-slate-400">Explorar pods para agregar</div>
                </div>
                <div class="grid grid-cols-1 sm:grid-cols-[1fr_2fr_auto] gap-2">
                  <select v-model="groupBrowseNamespace" class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 focus:outline-none focus:ring-4 focus:ring-sky-400/20">
                    <option v-for="ns in namespaces" :key="ns" :value="ns">{{ ns }}</option>
                  </select>
                  <div class="relative">
                    <input v-model="groupBrowseQuery" placeholder="Filtrar por nombre…"
                           class="w-full px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 focus:outline-none focus:ring-4 focus:ring-sky-400/20">
                    <div v-if="groupBrowseLoading" class="absolute inset-0 grid place-items-center bg-black/20 rounded-lg">
                      <div class="w-5 h-5 border-2 border-white/30 border-t-sky-400 rounded-full animate-spin"></div>
                    </div>
                  </div>
                  <button @click="loadGroupBrowsePods"
                          class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-sm"
                          :title="'Cargar pods de ' + (groupBrowseNamespace || '—')">
                    {{ groupBrowseLoading ? 'Cargando…' : 'Cargar' }}
                  </button>
                </div>

                <div v-if="groupBrowsePods.length" class="rounded-xl border border-white/10 overflow-auto max-h-48 divide-y divide-white/5 bg-white/5">
                  <div v-for="pod in groupBrowsePods" :key="pod.name" class="flex items-center gap-3 px-3 py-2">
                    <div class="min-w-0">
                      <div class="font-mono text-sm truncate text-slate-100">{{ pod.name }}</div>
                      <div class="text-xs text-slate-400">{{ groupBrowseNamespace }} · {{ pod.status }}</div>
                    </div>
                    <button @click="addBrowseItemToGroup(pod.name)"
                            class="ml-auto px-3 py-1.5 rounded-full text-xs border border-sky-300/40 text-sky-200 bg-sky-500/10 hover:bg-sky-500/20">Agregar</button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        <!-- Right: activos -->
        <section class="overflow-y-auto">
          <div class="relative z-0 isolate rounded-2xl border border-white/10 bg-white/[0.04] shadow-[0_10px_30px_rgba(0,0,0,0.35)] p-4 lg:p-5 h-full">
            <div class="flex items-center justify-between mb-4">
              <h2 class="text-sky-200 font-semibold text-sm uppercase tracking-wide">Port Forwards Activos</h2>
              <div class="flex items-center gap-2">
                <button @click="Backend.StopAllPortForwards().then(refreshPortForwards)"
                        class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-sm">⏹ Detener todos</button>
                <button @click="refreshPortForwards"
                        class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-sm"
                        :title="'Actualizar (' + activePortForwards.length + ')'">
                  <span :class="{ 'animate-spin inline-block': isRefreshing }">⟳</span> Actualizar
                </button>
              </div>
            </div>

            <div v-if="activePortForwards.length === 0" class="text-sm text-slate-400">No hay port-forwards activos</div>

           <div
  v-else
  class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4"
>
  <div
    v-for="pf in activePortForwards"
    :key="pf.id"
    class="rounded-2xl border border-white/10 bg-white/5 backdrop-blur-sm p-4 shadow-lg hover:shadow-xl transition-all duration-200"
  >
    <!-- HEADER: NOMBRE + STATUS/BOTÓN -->
    <div class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <div
          class="font-mono text-sm truncate text-slate-100 font-semibold"
          :title="pf.podName"
        >
          {{ pf.podName }}
        </div>
      </div>

      <div class="flex flex-col items-end gap-2">
        <span
          :class="[
            'inline-flex items-center px-3 py-1 rounded-full text-xs font-medium border transition-colors whitespace-nowrap',
            pf.status === 'running'  ? 'bg-emerald-500/10 text-emerald-300 border-emerald-400/30' :
            pf.status === 'starting' ? 'bg-amber-500/10 text-amber-300 border-amber-400/30' :
            pf.status === 'failed'   ? 'bg-rose-500/10 text-rose-300 border-rose-400/30' :
                                       'bg-white/5 text-slate-200 border-white/10'
          ]"
        >
          {{ pf.status }}
        </span>

        <button
          @click="stopPortForwardFunc(pf.id)"
          class="px-3 py-1.5 rounded-full text-xs font-medium border border-rose-400/30 text-rose-300 bg-rose-500/10 hover:bg-rose-500/20 transition-colors whitespace-nowrap"
        >
          Detener
        </button>
      </div>
    </div>

    <!-- PUERTOS (SIEMPRE DEBAJO DEL HEADER, FULL WIDTH) -->
    <div class="mt-3">
      <div class="text-slate-400 text-xs uppercase tracking-wide">
        Puertos
      </div>
      <div class="flex items-center flex-wrap gap-2 mt-1">
        <span
          class="px-2 py-0.5 rounded-lg bg-emerald-500/10 text-emerald-300 font-mono text-xs border border-emerald-400/20"
        >
          Local: {{ pf.localPort }}
        </span>
        <span class="text-slate-400 text-xs">→</span>
        <span
          class="px-2 py-0.5 rounded-lg bg-blue-500/10 text-blue-300 font-mono text-xs border border-blue-400/20"
        >
          Remoto: {{ pf.remotePort }}
        </span>
        <span
          class="px-2 py-0.5 rounded-lg bg-white/5 text-slate-100 font-mono text-xs border border-white/10"
        >
          localhost:{{ pf.localPort }}
        </span>
      </div>
    </div>

    <!-- INFO EXTRA -->
    <div class="grid grid-cols-2 gap-3 mt-3 text-sm">
      <div>
        <div class="text-slate-400 text-xs uppercase tracking-wide">
          Namespace
        </div>
        <div
          class="font-mono truncate text-slate-100"
          :title="pf.namespace"
        >
          {{ pf.namespace }}
        </div>
      </div>

      <div>
        <div class="text-slate-400 text-xs uppercase tracking-wide">
          Iniciado
        </div>
        <div class="text-slate-200">
          {{ new Date(pf.startedAt).toLocaleTimeString('es-MX') }}
        </div>
      </div>
    </div>
  </div>
</div>

            <div class="mt-6 rounded-xl border border-white/10 bg-white/5 p-3 text-sm text-slate-200">
              <b>Tip:</b> Local = tu máquina · Remote = contenedor en Kubernetes.
            </div>
          </div>
        </section>
      </div>
    </div>

    <!-- Namespace Modal -->
    <div v-if="showNamespaceModal" class="fixed inset-0 z-50 grid place-items-center bg-black/50 backdrop-blur-sm p-4" @click="showNamespaceModal = false">
      <div class="w-full max-w-2xl rounded-2xl border border-white/10 bg-[#0b1424] shadow-2xl p-4 lg:p-5 card-glass" @click.stop>
        <div class="flex items-center justify-between mb-3">
          <h3 class="text-sky-200 font-semibold text-sm uppercase tracking-wide">Namespaces</h3>
          <button @click="showNamespaceModal = false" class="px-3 py-1.5 rounded-full border border-white/10 bg-white/5 hover:bg-white/10 text-sm">✕</button>
        </div>

        <div class="flex gap-2">
          <input v-model="newNamespace" type="text" placeholder="nuevo namespace"
                 class="flex-1 px-3 py-2 rounded-lg border border-white/10 bg-white/5 text-slate-100 focus:outline-none focus:ring-4 focus:ring-sky-400/20"
                 @keyup.enter="addNamespace">
          <button @click="addNamespace" :disabled="!bridgeUp"
                  class="px-3 py-2 rounded-lg bg-sky-300 hover:bg-sky-200 text-slate-900 text-sm font-semibold disabled:opacity-50">
            Agregar
          </button>
        </div>

        <div class="mt-4 rounded-xl border border-white/10 overflow-auto max-h-64 divide-y divide-white/5">
          <div v-for="(ns, idx) in namespaces" :key="idx" class="flex items-center justify-between px-3 py-2">
            <span class="truncate text-slate-100">{{ ns }}</span>
            <button @click="removeNamespace(ns)" :disabled="ns === 'qa-fifmx' || !bridgeUp"
                    class="px-3 py-1.5 rounded-full text-xs border border-rose-400/30 text-rose-300 bg-rose-500/10 hover:bg-rose-500/20 disabled:opacity-50">
              Eliminar
            </button>
          </div>
        </div>

        <div class="text-right mt-4">
          <button @click="showNamespaceModal = false" class="px-3 py-2 rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-sm">Cerrar</button>
        </div>
      </div>
    </div>

    <!-- Toasts -->
    <div class="fixed right-4 bottom-4 z-50 flex flex-col gap-2">
      <div v-for="t in toasts" :key="t.id"
           :class="['px-3 py-2 rounded-lg border shadow bg-[#0b1424] text-sm text-slate-100',
                    t.type === 'error' ? 'border-rose-400/30 bg-rose-500/10 text-rose-200' : 'border-white/10']">
        {{ t.msg }}
      </div>
    </div>

    <!-- Debug footer -->
    <div v-if="lastAddError" class="fixed left-3 right-3 bottom-3 z-40">
      <div class="rounded-xl border border-rose-400/30 bg-rose-500/10 p-3">
        <div class="font-mono text-sm text-rose-200"><strong>ADD Error:</strong><br>{{ lastAddError }}</div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.dark select,
.dark input[type="text"],
.dark input[type="number"],
.dark input[type="search"],
.dark input[type="password"],
.dark button {
  -webkit-appearance: none;
  appearance: none;
  background-color: rgba(255,255,255,0.05);
  color: #E5E7EB;
  border: 1px solid rgba(255,255,255,0.12);
  border-radius: 0.5rem;
  outline: none;
  box-shadow: none;
}

.dark input[type="number"]::-webkit-outer-spin-button,
.dark input[type="number"]::-webkit-inner-spin-button { -webkit-appearance: none; margin: 0; }
.dark input[type="number"] { -moz-appearance: textfield; }

.dark select {
  padding-right: 2.25rem;
  background-image: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' fill='none' viewBox='0 0 20 20'><path d='M6 8l4 4 4-4' stroke='%23BAE6FD' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'/></svg>");
  background-repeat: no-repeat;
  background-position: right 0.6rem center;
  background-size: 14px 14px;
}

.dark select:hover,
.dark input:hover,
.dark button:hover { background-color: rgba(255,255,255,0.08); }
.dark select:focus,
.dark input:focus {
  border-color: rgba(56,189,248,0.45);
  box-shadow: 0 0 0 .25rem rgba(56,189,248,0.18);
}

.dark *::-webkit-scrollbar { width: 10px; height: 10px; }
.dark *::-webkit-scrollbar-thumb { background: rgba(255,255,255,.14); border-radius: 999px; }
.dark *::-webkit-scrollbar-track { background: transparent; }

.card-glass { backdrop-filter: none; }
</style>
