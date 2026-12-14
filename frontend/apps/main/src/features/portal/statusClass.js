export const portalTicketStatusClass = (status) => {
  if (status === 'resolved') {
    return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
  }
  if (status === 'waiting') {
    return 'bg-amber-50 text-amber-700 dark:bg-amber-950 dark:text-amber-300'
  }
  return 'bg-blue-50 text-blue-700 dark:bg-blue-950 dark:text-blue-300'
}
