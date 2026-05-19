import z from 'zod'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { ForbiddenWords } from '@/features/forbidden-words'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

const forbiddenWordsSearchSchema = z.object({
  page: z.number().optional().catch(1),
  pageSize: z.number().optional().catch(10),
  filter: z.string().optional().catch(''),
})

export const Route = createFileRoute('/_authenticated/forbidden-words/')({
  beforeLoad: () => {
    const { auth } = useAuthStore.getState()

    if (!auth.user || auth.user.role < ROLE.ADMIN) {
      throw redirect({
        to: '/403',
      })
    }
  },
  validateSearch: forbiddenWordsSearchSchema,
  component: ForbiddenWords,
})
