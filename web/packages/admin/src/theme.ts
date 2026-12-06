// Тема Ant Design из дизайн-токенов (CSS-переменные --fs-* из tokens.css): значения меняются
// только в tokens.css, Ant Design выводит из них оттенки сам (каркас дизайн-системы, этап 0).
import type { ThemeConfig } from 'antd'

import { px, readTokens, type Tokens } from '@fs/shared/tokens'

export function themeFromTokens(t: Tokens = readTokens()): ThemeConfig {
  return {
    token: {
      colorPrimary: t['color-primary'],
      colorSuccess: t['color-success'],
      colorWarning: t['color-warning'],
      colorError: t['color-danger'],
      colorInfo: t['color-info'],
      colorTextBase: t['color-text'],
      colorBgLayout: t['color-bg'],
      colorBgContainer: t['color-surface'],
      colorBorder: t['color-border'],
      fontFamily: t['font-family'],
      fontSize: px(t['font-size'], 14),
      lineHeight: Number.parseFloat(t['line-height']) || 1.5,
      borderRadius: px(t['radius'], 6),
      borderRadiusSM: px(t['radius-sm'], 4),
      borderRadiusLG: px(t['radius-lg'], 8),
      controlHeight: px(t['control-height'], 32),
      boxShadow: t['shadow'],
    },
  }
}
