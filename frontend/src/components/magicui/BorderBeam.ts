// Adapted from magicuidesign/magicui apps/www/registry/magicui/border-beam.tsx.
// Kept as createElement calls so the file stays React-only inside a Vue project.
import { createElement as h, type CSSProperties } from 'react'
import { motion, type MotionStyle, type Transition } from 'motion/react'
import { cn } from './utils'

export interface BorderBeamProps {
  size?: number
  duration?: number
  delay?: number
  colorFrom?: string
  colorTo?: string
  transition?: Transition
  className?: string
  style?: CSSProperties
  reverse?: boolean
  initialOffset?: number
  borderWidth?: number
}

export function BorderBeam({
  className,
  size = 50,
  delay = 0,
  duration = 6,
  colorFrom = 'var(--td-brand-color)',
  colorTo = 'var(--td-brand-color)',
  transition,
  style,
  reverse = false,
  initialOffset = 0,
  borderWidth = 1,
}: BorderBeamProps) {
  return h(
    'span',
    {
      className:
        'pointer-events-none absolute inset-0 rounded-[inherit] border-(length:--border-beam-width) border-transparent mask-[linear-gradient(transparent,transparent),linear-gradient(#000,#000)] mask-intersect [mask-clip:padding-box,border-box]',
      style: { '--border-beam-width': `${borderWidth}px` } as CSSProperties,
    },
    h(motion.span, {
      className: cn(
        'absolute aspect-square motion-reduce:hidden',
        'bg-linear-to-l from-(--color-from) via-(--color-to) to-transparent',
        className,
      ),
      style: {
        width: size,
        offsetPath: `rect(0 auto auto 0 round ${size}px)`,
        '--color-from': colorFrom,
        '--color-to': colorTo,
        ...style,
      } as MotionStyle,
      initial: { offsetDistance: `${initialOffset}%` },
      animate: {
        offsetDistance: reverse
          ? [`${100 - initialOffset}%`, `${-initialOffset}%`]
          : [`${initialOffset}%`, `${100 + initialOffset}%`],
      },
      transition: {
        repeat: Infinity,
        ease: 'linear',
        duration,
        delay: -delay,
        ...transition,
      },
    }),
  )
}
