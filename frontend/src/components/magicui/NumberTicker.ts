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

  useEffect(() => {
    if (reduceMotion) return
    let timer: ReturnType<typeof setTimeout> | null = null
    if (isInView) {
      timer = setTimeout(() => {
        motionValue.set(direction === 'down' ? startValue : value)
      }, delay * 1000)
    }
    return () => {
      if (timer !== null) clearTimeout(timer)
    }
  }, [motionValue, isInView, delay, value, direction, startValue, reduceMotion])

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
