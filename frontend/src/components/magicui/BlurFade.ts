// Adapted from magicuidesign/magicui apps/www/registry/magicui/blur-fade.tsx.
import { createElement as h, type ReactNode } from 'react'
import { motion, useReducedMotion, type Variants } from 'motion/react'

const ENTER_DELAY = 0.04

export interface BlurFadeProps {
  children?: ReactNode
  className?: string
  duration?: number
  delay?: number
  offset?: number
  direction?: 'up' | 'down' | 'left' | 'right'
  blur?: string
  /** Optional text color; defaults to inheritance so page tokens still win. */
  color?: string
}

export function BlurFade({
  children,
  className,
  duration = 0.4,
  delay = 0,
  offset = 6,
  direction = 'down',
  blur = '6px',
  color = 'inherit',
}: BlurFadeProps) {
  const reduceMotion = useReducedMotion()
  if (reduceMotion) return h('span', { className, style: { color } }, children)

  const axis = direction === 'left' || direction === 'right' ? 'x' : 'y'
  const shift = direction === 'right' || direction === 'down' ? -offset : offset
  const variants: Variants = {
    hidden: { [axis]: shift, opacity: 0, filter: `blur(${blur})` },
    visible: { [axis]: 0, opacity: 1, filter: 'blur(0px)' },
  }

  return h(
    motion.span,
    {
      className,
      style: { color },
      initial: 'hidden',
      animate: 'visible',
      variants,
      transition: {
        delay: ENTER_DELAY + delay,
        duration,
        ease: 'easeOut',
      },
    },
    children,
  )
}
