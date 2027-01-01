// Adapted from magicuidesign/magicui apps/www/registry/magicui/number-ticker.tsx.
import { createElement as h, useEffect, useRef, type ComponentPropsWithoutRef } from 'react'
import { useInView, useMotionValue, useReducedMotion, useSpring } from 'motion/react'
import { cn, formatNumber } from './utils'

export interface NumberTickerProps extends Omit<ComponentPropsWithoutRef<'span'>, 'color'> {
  value: number
  startValue?: number
  direction?: 'up' | 'down'
  delay?: number
  decimalPlaces?: number
  /** Number color. Defaults to the current page accent. */
  color?: string
  className?: string
}

export function NumberTicker({
  value,
  startValue = 0,
  direction = 'up',
  delay = 0,
  decimalPlaces = 0,
  color = 'var(--td-brand-color)',
  className,
  style,
  ...props
}: NumberTickerProps) {
  const ref = useRef<HTMLSpanElement>(null)
  const reduceMotion = useReducedMotion()
  const endValue = direction === 'down' ? startValue : value
  const beginValue = direction === 'down' ? value : startValue
  const initialValue = reduceMotion ? endValue : beginValue
  const motionValue = useMotionValue(initialValue)
  const springValue = useSpring(motionValue, { damping: 60, stiffness: 100 })
  const isInView = useInView(ref, { once: true, margin: '0px' })
  const hasPlayed = useRef(false)

  useEffect(() => {
    if (reduceMotion || !isInView) return
    const target = direction === 'down' ? startValue : value
    if (hasPlayed.current) {
      // Only the first in-view update animates; later data refreshes snap to the new value.
      motionValue.jump(target)
      springValue.jump(target)
      if (ref.current) ref.current.textContent = formatNumber(target, decimalPlaces)
      return
    }
    hasPlayed.current = true
    const timer = setTimeout(() => motionValue.set(target), delay * 1000)
    return () => clearTimeout(timer)
  }, [motionValue, springValue, isInView, delay, value, direction, startValue, reduceMotion, decimalPlaces])

  useEffect(() => {
    if (reduceMotion) return
    return springValue.on('change', (latest) => {
      if (ref.current) ref.current.textContent = formatNumber(latest, decimalPlaces)
    })
  }, [springValue, decimalPlaces, reduceMotion])

  useEffect(() => {
    if (ref.current) {
      ref.current.textContent = formatNumber(reduceMotion ? initialValue : springValue.get(), decimalPlaces)
    }
  }, [springValue, decimalPlaces, reduceMotion, initialValue])

  return h(
    'span',
    {
      ...props,
      ref,
      className: cn(className),
      style: { color, ...style },
    },
    formatNumber(initialValue, decimalPlaces),
  )
}
