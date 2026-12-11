import type { ReactNode } from 'react'
import { modals } from '@mantine/modals'
import { notifications } from '@mantine/notifications'

export function notify(message: string, color?: string): void {
  notifications.show({ message, color })
}

/** Resolves true on confirm, false on cancel or dismiss. Needs <ModalsProvider>. */
export function confirmDialog(message: ReactNode): Promise<boolean> {
  return new Promise((resolve) => {
    modals.openConfirmModal({
      title: 'Please confirm',
      children: message,
      labels: { confirm: 'OK', cancel: 'Cancel' },
      onConfirm: () => resolve(true),
      onCancel: () => resolve(false),
      onClose: () => resolve(false), // no-op after a confirm: the promise is already settled
    })
  })
}
