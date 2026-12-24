<script setup lang="ts">
import { onMounted } from 'vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import {
  OAUTH_APP_TYPE_OPTIONS,
  OAUTH_PROVIDER_OPTIONS,
  useOAuthAppsPage,
} from './useOAuthAppsPage';

const {
  activeTab,
  loading,
  submitting,
  error,
  subjects,
  apps,
  filterProvider,
  filterKeyword,
  subjectDialogVisible,
  editingSubjectId,
  subjectForm,
  appDialogVisible,
  editingAppId,
  appForm,
  canCreate,
  canUpdate,
  canDelete,
  matchingSubjects,
  needsRedirectUri,
  loadAll,
  openCreateSubject,
  openEditSubject,
  submitSubject,
  removeSubject,
  openCreateApp,
  openEditApp,
  submitApp,
  removeApp,
} = useOAuthAppsPage();

onMounted(() => {
  void loadAll();
});
</script>

<template>
  <section class="page-stack">
    <div class="page-header">
      <div>
        <h2>第三方登录账号池</h2>
        <p class="muted">
          统一维护微信（PC 扫码 / 公众号 H5 /
          微信小程序）、QQ、抖音与快手的开放平台主体及应用凭证，供各产品按需选用。
        </p>
      </div>
      <div class="toolbar-actions">
        <el-button v-if="canCreate" @click="openCreateSubject">新建开放平台主体</el-button>
        <el-button v-if="canCreate" type="primary" @click="openCreateApp">新建应用账号</el-button>
      </div>
    </div>

    <RequestErrorAlert :error="error" />

    <el-card shadow="never">
      <div class="filter-bar">
        <el-select
          v-model="filterProvider"
          clearable
          placeholder="全部平台"
          style="width: 160px"
          @change="loadAll"
        >
          <el-option
            v-for="item in OAUTH_PROVIDER_OPTIONS"
            :key="item.value"
            :label="item.label"
            :value="item.value"
          />
        </el-select>
        <el-input
          v-model="filterKeyword"
          clearable
          placeholder="搜索名称或 AppID"
          style="width: 240px"
          @keyup.enter="loadAll"
        />
        <el-button :loading="loading" @click="loadAll">查询</el-button>
      </div>

      <el-tabs v-model="activeTab">
        <el-tab-pane :label="`应用账号池 (${apps.length})`" name="apps">
          <el-table :data="apps" :loading="loading" border stripe>
            <el-table-column prop="name" label="应用名称" min-width="150" />
            <el-table-column prop="providerLabel" label="平台" width="90" />
            <el-table-column prop="appTypeLabel" label="终端形态" width="130" />
            <el-table-column label="开放平台主体" min-width="140">
              <template #default="{ row }">{{ row.subjectName || '独立账号（无主体）' }}</template>
            </el-table-column>
            <el-table-column prop="appId" label="AppID / ClientKey" min-width="160" />
            <el-table-column label="密钥掩码" width="110">
              <template #default="{ row }">{{ row.config.secretMasked }}</template>
            </el-table-column>
            <el-table-column prop="productCount" label="引用产品" width="90" />
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-tag :type="row.status === 1 ? 'success' : 'info'">
                  {{ row.status === 1 ? '启用' : '停用' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="140" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canUpdate" link type="primary" @click="openEditApp(row)">
                  编辑
                </el-button>
                <el-button v-if="canDelete" link type="danger" @click="removeApp(row)">
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane :label="`开放平台主体 (${subjects.length})`" name="subjects">
          <el-table :data="subjects" :loading="loading" border stripe>
            <el-table-column prop="name" label="主体名称" min-width="180" />
            <el-table-column prop="providerLabel" label="平台" width="100" />
            <el-table-column prop="appCount" label="关联应用数" width="110" />
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-tag :type="row.status === 1 ? 'success' : 'info'">
                  {{ row.status === 1 ? '启用' : '停用' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="remark" label="备注" min-width="180" />
            <el-table-column label="操作" width="140" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canUpdate" link type="primary" @click="openEditSubject(row)">
                  编辑
                </el-button>
                <el-button v-if="canDelete" link type="danger" @click="removeSubject(row)">
                  删除
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <el-dialog
      v-model="subjectDialogVisible"
      :title="editingSubjectId === null ? '新建开放平台主体' : '编辑开放平台主体'"
      width="480px"
    >
      <el-form label-width="96px">
        <el-form-item label="所属平台">
          <el-select
            v-model="subjectForm.provider"
            :disabled="editingSubjectId !== null"
            style="width: 100%"
          >
            <el-option
              v-for="item in OAUTH_PROVIDER_OPTIONS"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="主体名称">
          <el-input v-model="subjectForm.name" placeholder="如：微信开放平台主体 A（XX科技）" />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="subjectForm.status">
            <el-radio :value="1">启用</el-radio>
            <el-radio :value="0">停用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="subjectForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="subjectDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitSubject">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="appDialogVisible"
      :title="editingAppId === null ? '新建第三方应用账号' : '编辑第三方应用账号'"
      width="560px"
    >
      <el-form label-width="110px">
        <el-form-item label="所属平台">
          <el-select
            v-model="appForm.provider"
            :disabled="editingAppId !== null"
            style="width: 100%"
            @change="appForm.subjectId = null"
          >
            <el-option
              v-for="item in OAUTH_PROVIDER_OPTIONS"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="终端形态">
          <el-select
            v-model="appForm.appType"
            :disabled="editingAppId !== null"
            style="width: 100%"
          >
            <el-option
              v-for="item in OAUTH_APP_TYPE_OPTIONS"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="开放平台主体">
          <el-select
            v-model="appForm.subjectId"
            clearable
            placeholder="可选：多端 UnionID 互通时绑定同一主体"
            style="width: 100%"
          >
            <el-option
              v-for="sub in matchingSubjects"
              :key="sub.id"
              :label="sub.name"
              :value="sub.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="应用名称">
          <el-input v-model="appForm.name" placeholder="如：微信PC扫码-主站 / 微信小程序-商城" />
        </el-form-item>
        <el-form-item label="AppID">
          <el-input v-model="appForm.appId" placeholder="第三方开放平台分配的 AppID / ClientKey" />
        </el-form-item>
        <el-form-item label="AppSecret">
          <el-input
            v-model="appForm.appSecret"
            type="password"
            show-password
            :placeholder="
              editingAppId === null ? '必填，后端 AES-256-GCM 加密存储' : '留空则保持原密钥不变'
            "
          />
        </el-form-item>
        <el-form-item v-if="needsRedirectUri" label="回调地址">
          <el-input
            v-model="appForm.redirectUri"
            placeholder="如 {web_url}/oauth/{product_key}/callback（变量在 url_vars 配置）"
          />
        </el-form-item>
        <el-form-item v-if="appForm.provider === 1 && appForm.appType === 2" label="公众号授权模式">
          <el-radio-group v-model="appForm.mpAuthScope">
            <el-radio value="snsapi_userinfo">弹窗授权（获取昵称头像与 UnionID）</el-radio>
            <el-radio value="snsapi_base">静默无感（仅取 OpenID / 同主体 UnionID）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="appForm.provider === 2" label="QQ UnionID">
          <el-switch v-model="appForm.unionIdEnabled" active-text="开启（未过审自动降级）" />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="appForm.status">
            <el-radio :value="1">启用</el-radio>
            <el-radio :value="0">停用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="appForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="appDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitApp">保存</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.page-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
}

.toolbar-actions,
.filter-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  align-items: center;
  margin-bottom: 16px;
}

.muted {
  color: var(--el-text-color-secondary);
  margin: 4px 0 0;
  font-size: 13px;
}
</style>
