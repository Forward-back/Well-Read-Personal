// Adapted from magicuidesign/magicui apps/www/registry/magicui/shine-border.tsx.
import { createElement as h, type CSSProperties, type HTMLAttributes } from 'react'
import { cn } from './utils'

export interface ShineBorderProps extends HTMLAttributes<HTMLSpanElement> {
  borderWidth?: number
  duration?: number
  shineColor?: string | string[]
}

export function ShineBorder({
  borderWidth = 1,
  duration = 8,
  shineColor = 'var(--td-brand-color)',
  className,
  style,
  ...props
}: ShineBorderProps) {
  const color = Array.isArray(shineColor) ? shineColor.join(',') : shineColor
  return h('span', {
    ...props,
    style: {
      '--duration': `${duration}s`,
      position: 'absolute',
      inset: 0,
      width: '100%',
      height: '100%',
      boxSizing: 'border-box',
      borderRadius: 'inherit',
      pointerEvents: 'none',
      backgroundImage: `radial-gradient(transparent,transparent,${color},transparent,transparent)`,
      backgroundSize: '300% 300%',
      mask: 'linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0)',
      WebkitMask: 'linear-gradient(#fff 0 0) content-box, linear-gradient(#fff 0 0)',
      WebkitMaskComposite: 'xor',
      maskComposite: 'exclude',
      padding: `${borderWidth}px`,
      ...style,
    } as CSSProperties,
    className: cn('wr-shine-border', className),
  })
}
