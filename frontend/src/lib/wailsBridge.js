// JS puro: pequeño wrapper defensivo sobre window.go.main.App
function getApp() {
  const app = window?.go?.main?.App
  if (!app) throw new Error('Backend Wails no disponible')
  return app
}

export const Backend = {
  // sanity
  Ping: () => getApp().Ping(),

  // namespaces
  GetNamespaces: () => getApp().GetNamespaces(),
  AddNamespace: (ns) => getApp().AddNamespace(ns),
  RemoveNamespace: (ns) => getApp().RemoveNamespace(ns),

  // pods live
  GetPods: (ns) => getApp().GetPods(ns),
  SearchPods: (ns, q) => getApp().SearchPods(ns, q),

  // port-forwards
  StartPortForward: (ns, pod, l, r) => getApp().StartPortForward(ns, pod, l, r),
  StopPortForward: (id) => getApp().StopPortForward(id),
  GetPortForwards: () => getApp().GetPortForwards(),
  StopAllPortForwards: () => getApp().StopAllPortForwards(),

  // groups
  GetNamespaceGroups: () => getApp().GetNamespaceGroups(),
  CreateNamespaceGroup: (name, namespaces) => getApp().CreateNamespaceGroup(name, namespaces),
  UpdateNamespaceGroup: (id, name, namespaces) => getApp().UpdateNamespaceGroup(id, name, namespaces),
  DeleteNamespaceGroup: (id) => getApp().DeleteNamespaceGroup(id),

  // pods en grupos
  AddPodToGroup: (groupId, pod) => getApp().AddPodToGroup(groupId, pod),
  RemovePodFromGroup: (groupId, namespace, podName, localPort, remotePort) =>
    getApp().RemovePodFromGroup(groupId, namespace, podName, localPort, remotePort),
  ClearGroupPods: (groupId) => getApp().ClearGroupPods(groupId),

  // ✅ NUEVO: actualizar puertos de un pod dentro del grupo (persistente)
  UpdateGroupPodPorts: (groupId, namespace, podName, localPort, remotePort) =>
    getApp().UpdateGroupPodPorts(groupId, namespace, podName, localPort, remotePort),

  // grupal PF
  StartGroupPortForwards: (groupId) => getApp().StartGroupPortForwards(groupId),
}
