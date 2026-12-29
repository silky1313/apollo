import type { ReactNode } from 'react'
import { LazyMotion, MotionConfig, domMax, m } from 'motion/react'

export const EASE_OUT = [0.22, 1, 0.36, 1] as const

export const SPRING_NAV = {
  type: 'spring',
  stiffness: 460,
  damping: 36,
  mass: 0.8,
} as const

export const SPRING_SNAPPY = {
  type: 'spring',
  stiffness: 520,
  damping: 34,
  mass: 0.65,
} as const

export const FAST_TRANSITION = {
  duration: 0.18,
  ease: EASE_OUT,
} as const

export const MODAL_TRANSITION = {
  duration: 0.16,
  ease: EASE_OUT,
} as const

export const TAP_CARD = { scale: 0.985 } as const
export const TAP_BUTTON = { scale: 0.97 } as const

export function MotionProvider({ children }: { children: ReactNode }) {
  return (
    <LazyMotion features={domMax}>
      <MotionConfig reducedMotion="user">{children}</MotionConfig>
    </LazyMotion>
  )
}

export function PageTransition({
  children,
  className = 'min-h-full',
  fadeOnly = false,
}: {
  children: ReactNode
  className?: string
  fadeOnly?: boolean
}) {
  return (
    <m.div
      initial={fadeOnly ? { opacity: 0 } : { opacity: 0, y: 6 }}
      animate={fadeOnly ? { opacity: 1 } : { opacity: 1, y: 0 }}
      transition={FAST_TRANSITION}
      className={className}
    >
      {children}
    </m.div>
  )
}
