import { del, get, post, postUpload, put } from "../../utils/request";

export interface SkillCatalogFileContent {
  path: string;
  size: number;
  encoding: string;
  content?: string;
  media_type?: string;
  truncated?: boolean;
  binary?: boolean;
}

// Skill信息
export interface SkillInfo {
  name: string;
  description: string;
}

export interface SkillCatalogInstall {
  skill_id: string;
  sandbox_config_id: string;
  sandbox_config_name?: string;
  sandbox_type?: string;
  status: string;
  enabled: boolean;
  error?: string;
  bundle_sha256?: string;
  updated_at: string;
}

export interface SkillCatalogItem {
  id: string;
  department_id?: string;
  can_edit?: boolean;
  name: string;
  version?: string;
  description?: string;
  bundle_sha256?: string;
  enabled?: boolean;
  created_at: string;
  updated_at: string;
  installations: SkillCatalogInstall[];
}

export interface SkillCatalogRegisterResult {
  id: string;
  name: string;
  version?: string;
  description?: string;
}

export interface SelectableSkill {
  id: string
  department_id?: string
  name: string
  version?: string
  description?: string
}

export function listSkillCatalog() {
  return get<{ data: SkillCatalogItem[] }>('/api/v1/skills/catalog');
}

// 问答技能选择器：所有登录成员可读，只返回启用中的技能。
export function listSelectableSkills() {
  return get<{ data: SelectableSkill[] }>('/api/v1/skills/selectable');
}

export interface SkillUsageWeek {
  week_start: string
  count: number
}

export interface SkillUsageStats {
  skill_id: string
  calls_30_days: number
  last_used_at?: string
  weeks: SkillUsageWeek[]
}

// 技能使用统计：只统计智能体回合；成功绑定技能的执行每次记一条。
export function getSkillCatalogUsage(id: string) {
  return get<{ data: SkillUsageStats }>(
    '/api/v1/skills/catalog/' + encodeURIComponent(id) + '/usage',
  )
}

export function setSkillCatalogEnabled(id: string, enabled: boolean) {
  return put('/api/v1/skills/catalog/' + encodeURIComponent(id) + '/enabled', { enabled });
}

export function updateSkillCatalog(
  id: string,
  payload: { name?: string; version?: string; description?: string; instructions?: string },
) {
  return put('/api/v1/skills/catalog/' + encodeURIComponent(id), payload);
}

export interface SkillCatalogContentInput {
  name: string
  description: string
  version?: string
  instructions: string
}

export function createSkillCatalogContent(payload: SkillCatalogContentInput) {
  return post<{ data: SkillCatalogRegisterResult }>('/api/v1/skills/catalog', payload);
}

export function registerSkillCatalogFromFile(
  file: File,
  onProgress?: (percent: number) => void,
) {
  const form = new FormData();
  form.append('file', file);
  return postUpload('/api/v1/skills/catalog', form, (e: any) => {
    if (e.total) onProgress?.(Math.round((e.loaded * 100) / e.total));
  }, { timeout: 5 * 60 * 1000 }) as Promise<{ data: SkillCatalogRegisterResult }>;
}

export function deleteSkillCatalog(catalogId: string) {
  return del(`/api/v1/skills/catalog/${catalogId}`);
}

export function getCatalogSkillFile(catalogId: string, path: string) {
  return get<{ data: SkillCatalogFileContent }>(`/api/v1/skills/catalog/${catalogId}/files/content`, {
    params: { path },
  });
}
