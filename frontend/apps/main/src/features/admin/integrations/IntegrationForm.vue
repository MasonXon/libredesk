<template>
  <form novalidate class="integration-form space-y-6 w-full max-w-3xl">
    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <h4 class="ui-subheading">{{ $t('admin.integrations.connection') }}</h4>
      </div>
      <div class="p-5">
        <FormGrid class="integration-grid">
          <FormField v-slot="{ componentField }" name="name">
            <FormItem>
              <FormLabel>{{ $t('globals.terms.name') }}</FormLabel>
              <FormControl>
                <Input type="text" v-bind="componentField" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField, handleChange }" name="enabled">
            <FormItem>
              <SwitchField
                :title="$t('globals.terms.enabled')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
              <FormMessage />
            </FormItem>
          </FormField>

          <template v-if="provider === 'gitlab'">
            <FormField v-slot="{ componentField }" name="base_url">
              <FormItem>
                <FormLabel>{{ $t('admin.integrations.gitlab.baseURL') }}</FormLabel>
                <FormControl>
                  <Input
                    type="url"
                    placeholder="https://gitlab.example.com"
                    v-bind="componentField"
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField }" name="api_token">
              <FormItem>
                <div class="flex items-center gap-2">
                  <FormLabel>{{ $t('admin.integrations.gitlab.token') }}</FormLabel>
                  <Badge v-if="hasToken" variant="secondary" class="text-xs">
                    {{ $t('admin.integrations.hasToken') }}
                  </Badge>
                </div>
                <FormControl>
                  <Input
                    type="password"
                    autocomplete="new-password"
                    :placeholder="tokenPlaceholder"
                    v-bind="componentField"
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField, handleChange }" name="projects">
              <FormItem>
                <FormLabel>{{ $t('admin.integrations.gitlab.projects') }}</FormLabel>
                <FormControl>
                  <TagsInput
                    :modelValue="componentField.modelValue || []"
                    @update:modelValue="handleChange"
                  >
                    <TagsInputItem
                      v-for="item in componentField.modelValue || []"
                      :key="item"
                      :value="item"
                    >
                      <TagsInputItemText />
                      <TagsInputItemDelete />
                    </TagsInputItem>
                    <TagsInputInput placeholder="group/project" />
                  </TagsInput>
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.gitlab.projects.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>

          </template>

          <template v-else>
            <FormField v-slot="{ componentField }" name="api_token">
              <FormItem>
                <div class="flex items-center gap-2">
                  <FormLabel>{{ $t('admin.integrations.github.token') }}</FormLabel>
                  <Badge v-if="hasToken" variant="secondary" class="text-xs">
                    {{ $t('admin.integrations.hasToken') }}
                  </Badge>
                </div>
                <FormControl>
                  <Input
                    type="password"
                    autocomplete="new-password"
                    :placeholder="tokenPlaceholder"
                    v-bind="componentField"
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField, handleChange }" name="repositories">
              <FormItem>
                <FormLabel>{{ $t('admin.integrations.github.repositories') }}</FormLabel>
                <FormControl>
                  <TagsInput
                    :modelValue="componentField.modelValue || []"
                    @update:modelValue="handleChange"
                  >
                    <TagsInputItem
                      v-for="item in componentField.modelValue || []"
                      :key="item"
                      :value="item"
                    >
                      <TagsInputItemText />
                      <TagsInputItemDelete />
                    </TagsInputItem>
                    <TagsInputInput placeholder="owner/repo" />
                  </TagsInput>
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.github.repositories.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField, handleChange }" name="tls_insecure">
              <FormItem>
                <SwitchField
                  :title="$t('admin.integrations.github.tlsInsecure')"
                  :description="$t('admin.integrations.github.tlsInsecure.description')"
                  :checked="componentField.modelValue"
                  @update:checked="handleChange"
                />
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField }" name="ca_cert">
              <FormItem>
                <FormLabel>{{ $t('admin.integrations.github.caCert') }}</FormLabel>
                <FormControl>
                  <Textarea rows="4" class="font-mono text-xs" v-bind="componentField" />
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.github.caCert.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>
          </template>
        </FormGrid>
      </div>
    </section>

    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <h4 class="ui-subheading">{{ $t('admin.integrations.sync') }}</h4>
      </div>
      <div class="space-y-5 p-5">
        <FormGrid class="integration-grid">
          <FormField v-slot="{ componentField }" name="sync_interval">
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.syncInterval') }}</FormLabel>
              <FormControl>
                <Input type="text" placeholder="60s" v-bind="componentField" />
              </FormControl>
              <FormDescription>
                {{ $t('admin.integrations.syncInterval.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>

        <div class="grid gap-5 lg:grid-cols-2">
          <div class="rounded-md border border-border">
            <div class="border-b border-border bg-muted/30 px-4 py-3">
              <h5 class="ui-subheading">
                {{ $t('admin.integrations.direction.inbound') }}
              </h5>
              <p class="mt-1 text-sm text-muted-foreground">
                {{ $t('admin.integrations.direction.inbound.description') }}
              </p>
            </div>
            <div class="p-4">
              <FormField v-slot="{ componentField, handleChange }" name="inbound_enabled">
                <FormItem>
                  <SwitchField
                    :title="$t('globals.terms.enabled')"
                    :checked="componentField.modelValue"
                    @update:checked="handleChange"
                  />
                  <FormMessage />
                </FormItem>
              </FormField>

              <FormGrid v-if="form.values.inbound_enabled" class="integration-grid mt-4">
                <FormField v-slot="{ componentField }" name="inbox_id">
                  <FormItem>
                    <FormLabel>{{ $t('admin.integrations.inboxId') }}</FormLabel>
                    <FormControl>
                      <Input type="number" min="0" v-bind="componentField" />
                    </FormControl>
                    <FormDescription>
                      {{ $t('admin.integrations.inboxId.description') }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField v-slot="{ componentField, handleChange }" name="close_on_close">
                  <FormItem>
                    <SwitchField
                      :title="$t('admin.integrations.closeOnClose')"
                      :description="$t('admin.integrations.closeOnClose.description')"
                      :checked="componentField.modelValue"
                      @update:checked="handleChange"
                    />
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField
                  v-if="form.values.close_on_close"
                  v-slot="{ componentField }"
                  name="closed_status"
                >
                  <FormItem>
                    <FormLabel>{{ $t('admin.integrations.closedStatus') }}</FormLabel>
                    <FormControl>
                      <Input type="text" placeholder="Closed" v-bind="componentField" />
                    </FormControl>
                    <FormDescription>
                      {{ $t('admin.integrations.closedStatus.description') }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField
                  v-slot="{ componentField, handleChange }"
                  name="baseline_on_first_run"
                >
                  <FormItem>
                    <SwitchField
                      :title="$t('admin.integrations.github.baselineOnFirstRun')"
                      :description="$t('admin.integrations.github.baselineOnFirstRun.description')"
                      :checked="componentField.modelValue"
                      @update:checked="handleChange"
                    />
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField v-slot="{ componentField, handleChange }" name="sync_comments">
                  <FormItem>
                    <SwitchField
                      :title="$t('admin.integrations.github.syncComments')"
                      :description="$t('admin.integrations.github.syncComments.description')"
                      :checked="componentField.modelValue"
                      @update:checked="handleChange"
                    />
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField v-slot="{ componentField, handleChange }" name="tags">
                  <FormItem>
                    <FormLabel>{{ $t('admin.integrations.github.tags') }}</FormLabel>
                    <FormControl>
                      <TagsInput
                        :modelValue="componentField.modelValue || []"
                        @update:modelValue="handleChange"
                      >
                        <TagsInputItem
                          v-for="item in componentField.modelValue || []"
                          :key="item"
                          :value="item"
                        >
                          <TagsInputItemText />
                          <TagsInputItemDelete />
                        </TagsInputItem>
                        <TagsInputInput placeholder="support" />
                      </TagsInput>
                    </FormControl>
                    <FormDescription>
                      {{ $t('admin.integrations.github.tags.description') }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField
                  v-if="provider === 'gitlab'"
                  v-slot="{ componentField, handleChange }"
                  name="mail_customer"
                >
                  <FormItem>
                    <SwitchField
                      :title="$t('admin.integrations.mailCustomer')"
                      :description="$t('admin.integrations.mailCustomer.description')"
                      :checked="componentField.modelValue"
                      @update:checked="handleChange"
                    />
                    <FormMessage />
                  </FormItem>
                </FormField>
              </FormGrid>
            </div>
          </div>

          <div class="rounded-md border border-border">
            <div class="border-b border-border bg-muted/30 px-4 py-3">
              <h5 class="ui-subheading">
                {{ $t('admin.integrations.direction.outbound') }}
              </h5>
              <p class="mt-1 text-sm text-muted-foreground">
                {{ $t('admin.integrations.direction.outbound.description') }}
              </p>
            </div>
            <div class="p-4">
              <FormField v-slot="{ componentField, handleChange }" name="outbound_enabled">
                <FormItem>
                  <SwitchField
                    :title="$t('globals.terms.enabled')"
                    :checked="componentField.modelValue"
                    @update:checked="handleChange"
                  />
                  <FormMessage />
                </FormItem>
              </FormField>

              <FormGrid v-if="form.values.outbound_enabled" class="integration-grid mt-4">
                <FormField v-slot="{ componentField }" name="trigger_tag">
                  <FormItem>
                    <FormLabel>{{ $t('admin.integrations.outbound.triggerTag') }}</FormLabel>
                    <FormControl>
                      <Input type="text" v-bind="componentField" />
                    </FormControl>
                    <FormDescription>
                      {{ $t('admin.integrations.outbound.triggerTag.description') }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>

                <FormField v-slot="{ componentField, handleChange }" name="labels">
                  <FormItem>
                    <FormLabel>{{ $t('admin.integrations.outbound.labels') }}</FormLabel>
                    <FormControl>
                      <TagsInput
                        :modelValue="componentField.modelValue || []"
                        @update:modelValue="handleChange"
                      >
                        <TagsInputItem
                          v-for="item in componentField.modelValue || []"
                          :key="item"
                          :value="item"
                        >
                          <TagsInputItemText />
                          <TagsInputItemDelete />
                        </TagsInputItem>
                        <TagsInputInput placeholder="support" />
                      </TagsInput>
                    </FormControl>
                    <FormDescription>
                      {{ $t('admin.integrations.outbound.labels.description') }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>

                <template v-if="provider === 'gitlab'">
                  <FormField v-slot="{ componentField }" name="sla_warn_mode">
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.slaWarnMode') }}</FormLabel>
                      <FormControl>
                        <Select v-bind="componentField">
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              <SelectItem value="fixed">
                                {{ $t('admin.integrations.slaWarnMode.fixed') }}
                              </SelectItem>
                              <SelectItem value="auto">
                                {{ $t('admin.integrations.slaWarnMode.auto') }}
                              </SelectItem>
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                      </FormControl>
                      <FormDescription>
                        {{ $t('admin.integrations.slaWarnMode.description') }}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-if="slaWarnMode === 'fixed'"
                    v-slot="{ componentField }"
                    name="sla_warn_before"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.slaWarnBefore') }}</FormLabel>
                      <FormControl>
                        <Input type="text" placeholder="30m" v-bind="componentField" />
                      </FormControl>
                      <FormDescription>
                        {{ $t('admin.integrations.slaWarnBefore.description') }}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  </FormField>
                </template>
              </FormGrid>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <h4 class="ui-subheading">{{ $t('admin.integrations.redaction') }}</h4>
      </div>
      <div class="p-5">
        <FormGrid class="integration-grid">
          <FormField v-slot="{ componentField, handleChange }" name="redaction_enabled">
            <FormItem>
              <SwitchField
                :title="$t('admin.integrations.redaction.enabled')"
                :description="$t('admin.integrations.redaction.enabled.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField, handleChange }" name="redaction_terms">
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.redaction.terms') }}</FormLabel>
              <FormControl>
                <TagsInput
                  :modelValue="componentField.modelValue || []"
                  @update:modelValue="handleChange"
                >
                  <TagsInputItem
                    v-for="item in componentField.modelValue || []"
                    :key="item"
                    :value="item"
                  >
                    <TagsInputItemText />
                    <TagsInputItemDelete />
                  </TagsInputItem>
                  <TagsInputInput
                    :placeholder="$t('admin.integrations.redaction.terms.placeholder')"
                  />
                </TagsInput>
              </FormControl>
              <FormDescription>
                {{ $t('admin.integrations.redaction.terms.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField, handleChange }" name="ai_redaction_enabled">
            <FormItem>
              <SwitchField
                :title="$t('admin.integrations.aiRedaction.enabled')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField }" name="ai_redaction_provider_id">
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.aiRedaction.provider') }}</FormLabel>
              <FormControl>
                <Select v-bind="componentField">
                  <SelectTrigger>
                    <SelectValue
                      :placeholder="$t('admin.integrations.aiRedaction.provider.placeholder')"
                    />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem :value="0">
                        {{ $t('globals.terms.none') }}
                      </SelectItem>
                      <SelectItem
                        v-for="provider in aiProviders"
                        :key="provider.id"
                        :value="provider.id"
                      >
                        {{ provider.name }}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </FormControl>
              <FormDescription>
                {{
                  aiProviders.length
                    ? $t('admin.integrations.aiRedaction.provider.description')
                    : $t('admin.integrations.aiRedaction.noProvider')
                }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </div>
    </section>

    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <h4 class="ui-subheading">{{ $t('admin.integrations.inboundWebhook') }}</h4>
      </div>
      <div class="space-y-5 p-5">
        <p v-if="isNewForm" class="text-sm text-muted-foreground">
          {{ $t('admin.integrations.webhookUrlAfterSave') }}
        </p>
        <div v-else class="space-y-2">
          <Label class="text-muted-foreground">{{ $t('admin.integrations.webhookUrl') }}</Label>
          <div class="flex items-center gap-2">
            <Input :model-value="webhookUrl" readonly class="font-mono text-xs" />
            <CopyButton :text="webhookUrl" />
          </div>
        </div>

        <FormField v-slot="{ componentField }" name="webhook_secret">
          <FormItem>
            <FormLabel>{{ $t('admin.integrations.webhookSecret') }}</FormLabel>
            <div class="flex items-center gap-2">
              <FormControl>
                <Input type="password" autocomplete="new-password" v-bind="componentField" />
              </FormControl>
              <CopyButton
                :text="componentField.modelValue"
                :disabled="!componentField.modelValue"
              />
            </div>
            <FormMessage />
          </FormItem>
        </FormField>

        <div class="rounded-md border border-border bg-muted/30 p-4 text-sm text-muted-foreground">
          <p>{{ $t('admin.integrations.webhookInstructions.direction') }}</p>
          <ul class="mt-3 list-disc space-y-1 pl-5">
            <li>
              {{
                provider === 'gitlab'
                  ? $t('admin.integrations.webhookInstructions.gitlab')
                  : $t('admin.integrations.webhookInstructions.github')
              }}
            </li>
            <li>{{ $t('admin.integrations.webhookInstructions.contentType') }}</li>
            <li>{{ $t('admin.integrations.webhookInstructions.rootUrl') }}</li>
            <li v-if="!isNewForm" class="text-muted-foreground">
              {{ $t('admin.integrations.webhookInstructions.upgrade') }}
            </li>
          </ul>
        </div>
      </div>
    </section>

    <div class="border-t border-border pt-4">
      <slot name="footer"></slot>
    </div>
  </form>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FormGrid from '@shared-ui/components/FormGrid.vue'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import { Badge } from '@shared-ui/components/ui/badge'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage
} from '@shared-ui/components/ui/form'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import { Textarea } from '@shared-ui/components/ui/textarea'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select'
import {
  TagsInput,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText
} from '@shared-ui/components/ui/tags-input'
import CopyButton from '@/components/button/CopyButton.vue'

const props = defineProps({
  form: {
    type: Object,
    required: true
  },
  provider: {
    type: String,
    required: true
  },
  isNewForm: {
    type: Boolean,
    default: false
  },
  hasToken: {
    type: Boolean,
    default: false
  },
  aiProviders: {
    type: Array,
    default: () => []
  },
  webhookUrl: {
    type: String,
    default: ''
  }
})

const { t } = useI18n()

const slaWarnMode = computed(() => props.form.values.sla_warn_mode || 'fixed')

const tokenPlaceholder = computed(() =>
  props.hasToken
    ? t('admin.integrations.token.description')
    : t('admin.integrations.tokenPlaceholder')
)
</script>

<style scoped>
.integration-form {
  container-type: inline-size;
}

.integration-grid.form-grid {
  grid-template-columns: minmax(0, 1fr);
}

@container (min-width: 36rem) {
  .integration-grid.form-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
