export function restrictDebugShortcuts() {
  const blockContextMenu = (event: MouseEvent) => event.preventDefault()
  function blockShortcut(event: KeyboardEvent) {
    const { code, ctrlKey, shiftKey } = event
    if (
      code === 'F12' ||
      (shiftKey && code === 'F10') ||
      (ctrlKey && shiftKey && (code === 'KeyI' || code === 'KeyC'))
    ) {
      event.preventDefault()
    }
  }

  document.addEventListener('contextmenu', blockContextMenu)
  document.addEventListener('keydown', blockShortcut)
  return () => {
    document.removeEventListener('contextmenu', blockContextMenu)
    document.removeEventListener('keydown', blockShortcut)
  }
}
