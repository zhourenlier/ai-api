<script setup lang="ts">
import { useCryptoDebugPage } from './useCryptoDebugPage';

const {
  encryptInput,
  encryptLoading,
  encryptError,
  encryptResult,
  encryptEnvelopeJson,
  decryptTarget,
  decryptPayloadInput,
  decryptKeyInput,
  decryptAesKeyInput,
  decryptLoading,
  decryptError,
  decryptPlaintext,
  decryptAesKeyOutput,
  handleEncrypt,
  fillDecryptFromEncrypt,
  handleDecrypt,
} = useCryptoDebugPage();
</script>

<template>
  <section class="crypto-debug-page">
    <el-alert
      type="info"
      :closable="false"
      show-icon
      title="传输层混合加解密调试工具（RSA-OAEP-2048 + AES-256-GCM），每次加解密均受 system.crypto.debug 权限校验并记入管理员操作审计日志。"
    />

    <div class="crypto-grid">
      <el-card shadow="never">
        <template #header>
          <div class="card-head">
            <span>请求参数加密</span>
            <el-tag v-if="encryptResult" size="small" type="success">
              全局模式: {{ encryptResult.mode }}
            </el-tag>
          </div>
        </template>

        <el-form label-position="top">
          <el-form-item label="明文 JSON">
            <el-input
              v-model="encryptInput"
              type="textarea"
              :rows="6"
              placeholder="输入合法 JSON"
            />
          </el-form-item>
          <div class="actions">
            <el-button type="primary" :loading="encryptLoading" @click="handleEncrypt">
              生成请求密文信封
            </el-button>
            <el-button v-if="encryptResult" @click="fillDecryptFromEncrypt">
              填入右侧验证解密
            </el-button>
          </div>
        </el-form>

        <el-alert
          v-if="encryptError"
          type="error"
          :title="encryptError"
          :closable="false"
          class="mt"
        />

        <template v-if="encryptResult">
          <el-divider />
          <el-form label-position="top">
            <el-form-item label="请求头要求">
              <el-tag size="small">X-Encrypt: v1</el-tag>
            </el-form-item>
            <el-form-item label="请求密文信封（POST/PATCH Body）">
              <el-input :model-value="encryptEnvelopeJson" type="textarea" :rows="6" readonly />
            </el-form-item>
            <el-form-item label="本次随机 AES-256 密钥（Base64，可用于解密对应响应）">
              <el-input :model-value="encryptResult.aesKeyBase64" readonly />
            </el-form-item>
          </el-form>
        </template>
      </el-card>

      <el-card shadow="never">
        <template #header>
          <div class="card-head">
            <span>抓包密文解密</span>
            <el-select v-model="decryptTarget" size="small" style="width: 150px">
              <el-option label="解密请求信封" value="request" />
              <el-option label="解密响应 data" value="response" />
            </el-select>
          </div>
        </template>

        <el-form label-position="top">
          <el-form-item
            :label="
              decryptTarget === 'request'
                ? '请求密文信封 JSON（{ key, iv, data }）'
                : '响应密文 JSON（{ enc, iv, ct } 或整段响应信封）'
            "
          >
            <el-input
              v-model="decryptPayloadInput"
              type="textarea"
              :rows="6"
              placeholder="粘贴抓包 JSON 内容"
            />
          </el-form-item>

          <template v-if="decryptTarget === 'response'">
            <el-form-item label="对应请求的 RSA 加密 key（推荐，与下方 AES 密钥二选一）">
              <el-input
                v-model="decryptKeyInput"
                placeholder="粘贴对应请求的 envelope.key 或 X-Encrypt-Key"
              />
            </el-form-item>
            <el-form-item label="或直接填本次临时 AES-256 密钥（Base64）">
              <el-input v-model="decryptAesKeyInput" placeholder="可选：32 字节 Base64 AES 密钥" />
            </el-form-item>
          </template>

          <div class="actions">
            <el-button type="primary" :loading="decryptLoading" @click="handleDecrypt">
              执行解密
            </el-button>
          </div>
        </el-form>

        <el-alert
          v-if="decryptError"
          type="error"
          :title="decryptError"
          :closable="false"
          class="mt"
        />

        <template v-if="decryptPlaintext">
          <el-divider />
          <el-form label-position="top">
            <el-form-item label="还原后的明文 JSON">
              <el-input :model-value="decryptPlaintext" type="textarea" :rows="7" readonly />
            </el-form-item>
            <el-form-item v-if="decryptAesKeyOutput" label="解出的临时 AES-256 密钥（Base64）">
              <el-input :model-value="decryptAesKeyOutput" readonly />
            </el-form-item>
          </el-form>
        </template>
      </el-card>
    </div>
  </section>
</template>

<style scoped>
.crypto-debug-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.crypto-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(420px, 1fr));
  gap: 16px;
}

.card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-weight: 600;
}

.actions {
  display: flex;
  gap: 10px;
}

.mt {
  margin-top: 12px;
}
</style>
