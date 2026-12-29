<template>
  <form novalidate class="integration-form space-y-6 w-full">
    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h4 class="ui-subheading">{{ $t('admin.integrations.connection') }}</h4>
            <p class="ui-description mt-1">
              {{ $t('admin.integrations.connection.description') }}
            </p>
          </div>
          <FormField v-slot="{ componentField, handleChange }" name="enabled">
            <FormItem class="flex flex-col items-end gap-1 space-y-0">
              <div class="flex items-center gap-2">
                <Label :id="enabledLabelId">{{ $t('globals.terms.enabled') }}</Label>
                <Switch
                  :checked="componentField.modelValue"
                  :aria-labelledby="enabledLabelId"
                  @update:checked="handleChange"
                />
              </div>
              <FormMessage />
            </FormItem>
          </FormField>
        </div>
      </div>
      <div class="space-y-5 p-5">
        <FormGrid class="settings-grid">
          <FormField v-slot="{ componentField }" name="name">
            <FormItem class="col-span-full">
              <FormLabel>{{ $t('globals.terms.name') }}</FormLabel>
              <FormControl>
                <Input type="text" v-bind="componentField" />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField }" name="base_url">
            <FormItem>
              <div class="flex min-h-5 items-center gap-2">
                <FormLabel>
                  {{
                    provider === 'gitlab'
                      ? $t('admin.integrations.gitlab.baseURL')
                      : provider === 'scion'
                        ? $t('admin.integrations.scion.baseURL')
                        : $t('admin.integrations.github.baseURL')
                  }}
                </FormLabel>
              </div>
              <FormControl>
                <Input
                  type="url"
                  class="h-9"
                  :placeholder="baseURLPlaceholder"
                  v-bind="componentField"
                />
              </FormControl>
              <FormDescription v-if="provider === 'github'">
                {{ $t('admin.integrations.github.baseURL.description') }}
              </FormDescription>
              <FormDescription v-else-if="provider === 'scion'">
                {{ $t('admin.integrations.scion.baseURL.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-slot="{ componentField }" name="api_token">
            <FormItem>
              <div class="flex min-h-5 items-center gap-2">
                <FormLabel>
                  {{
                    provider === 'gitlab'
                      ? $t('admin.integrations.gitlab.token')
                      : provider === 'scion'
                        ? $t('admin.integrations.scion.token')
                        : $t('admin.integrations.github.token')
                  }}
                </FormLabel>
                <Badge v-if="hasToken" variant="secondary" class="text-xs">
                  {{ $t('admin.integrations.hasToken') }}
                </Badge>
              </div>
              <FormControl>
                <Input
                  type="password"
                  autocomplete="new-password"
                  class="h-9"
                  :placeholder="tokenPlaceholder"
                  v-bind="componentField"
                />
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>

        <div
          v-if="provider === 'github' || provider === 'scion'"
          class="space-y-4 border-t border-border pt-5"
        >
          <div>
            <h5 class="ui-subheading">{{ $t('admin.integrations.tls') }}</h5>
            <p class="ui-description mt-1">{{ $t('admin.integrations.tls.description') }}</p>
          </div>
          <FormGrid class="settings-grid">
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

            <FormField
              v-if="!form.values.tls_insecure"
              v-slot="{ componentField }"
              name="ca_cert"
            >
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
          </FormGrid>
        </div>

        <div class="space-y-4 border-t border-border pt-5">
          <h5 class="ui-subheading">{{ $t('admin.integrations.webhook') }}</h5>
          <FormGrid class="settings-grid">
            <FormItem>
              <Label :for="webhookUrlId">{{ $t('admin.integrations.webhookUrl') }}</Label>
              <p v-if="isNewForm" class="text-sm text-muted-foreground">
                {{ $t('admin.integrations.webhookUrlAfterSave') }}
              </p>
              <div v-else class="flex items-center gap-2">
                <Input
                  :id="webhookUrlId"
                  :model-value="webhookUrl"
                  readonly
                  class="cursor-default bg-muted font-mono text-xs text-muted-foreground focus-visible:border-border-strong focus-visible:ring-0"
                />
                <CopyButton :text="webhookUrl" :disabled="!webhookUrl" />
              </div>
            </FormItem>

            <FormItem>
              <Label :for="webhookSecretId">{{ $t('admin.integrations.webhookSecret') }}</Label>
              <p v-if="isNewForm" class="text-sm text-muted-foreground">
                {{ $t('admin.integrations.webhookSecret.afterSave') }}
              </p>
              <div v-else class="flex items-center gap-2">
                <Input
                  :id="webhookSecretId"
                  :model-value="maskedWebhookSecret"
                  type="password"
                  readonly
                  autocomplete="new-password"
                  class="cursor-default bg-muted font-mono text-xs text-muted-foreground focus-visible:border-border-strong focus-visible:ring-0"
                />
                <CopyButton :text="webhookSecret" :disabled="!webhookSecret" />
              </div>
              <p class="ui-description">
                {{ $t('admin.integrations.webhookSecret.description') }}
              </p>
            </FormItem>
          </FormGrid>

          <div
            class="rounded-md border border-border bg-muted/30 p-4 text-sm text-muted-foreground"
          >
            <p>{{ $t('admin.integrations.webhookInstructions.direction') }}</p>
            <ul class="mt-3 list-disc space-y-1 pl-5">
              <li>
                {{
                  provider === 'gitlab'
                    ? $t('admin.integrations.webhookInstructions.gitlab')
                    : provider === 'scion'
                      ? $t('admin.integrations.webhookInstructions.scion')
                      : $t('admin.integrations.webhookInstructions.github')
                }}
              </li>
              <li>{{ $t('admin.integrations.webhookInstructions.contentType') }}</li>
              <li>{{ $t('admin.integrations.webhookInstructions.rootUrl') }}</li>
              <li v-if="provider === 'scion'">
                {{ $t('admin.integrations.scion.polling') }}
              </li>
              <li v-if="!isNewForm" class="text-muted-foreground">
                {{ $t('admin.integrations.webhookInstructions.upgrade') }}
              </li>
            </ul>
          </div>
        </div>
      </div>
    </section>

    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <h4 class="ui-subheading">{{ $t('admin.integrations.sync') }}</h4>
        <p class="ui-description mt-1">{{ $t('admin.integrations.sync.description') }}</p>
      </div>
      <div class="space-y-5 p-5">
        <FormGrid class="settings-grid">
          <FormField v-slot="{ componentField }" name="sync_direction">
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.direction.label') }}</FormLabel>
              <FormControl>
                <Select v-bind="componentField">
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value="inbound">
                        {{ $t('admin.integrations.direction.inbound') }}
                      </SelectItem>
                      <SelectItem value="outbound">
                        {{ $t('admin.integrations.direction.outbound') }}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </FormControl>
              <FormMessage />
            </FormItem>
          </FormField>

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

        <div
          v-if="directionAmbiguous"
          class="rounded-md border border-border bg-muted/30 px-4 py-3 text-sm text-muted-foreground"
        >
          {{ $t('admin.integrations.direction.ambiguous') }}
        </div>

        <div
          v-if="direction === 'inbound'"
          id="inboundBlock"
          class="ml-4 space-y-5 rounded-md border border-border bg-muted p-4"
        >
          <div>
            <h5 class="ui-subheading">{{ $t('admin.integrations.direction.inbound') }}</h5>
            <p class="ui-description mt-1">
              {{
                provider === 'scion'
                  ? $t('admin.integrations.scion.inbound.description')
                  : $t('admin.integrations.direction.inbound.description')
              }}
            </p>
          </div>

          <div class="space-y-4">
            <h6 class="text-sm font-semibold text-foreground">
              {{ $t('admin.integrations.inbound.group.import') }}
            </h6>
            <FormGrid class="settings-grid">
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

              <FormField v-slot="{ value, handleChange }" name="opened_status">
                <FormItem>
                  <FormLabel>{{ $t('admin.integrations.inbound.openedStatus') }}</FormLabel>
                  <FormControl>
                    <Select
                      :model-value="value || noStatus"
                      @update:model-value="
                        (selected) => handleChange(selected === noStatus ? '' : selected)
                      "
                    >
                      <SelectTrigger>
                        <SelectValue
                          :placeholder="$t('admin.integrations.inbound.openedStatus.description')"
                        />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          <SelectItem :value="noStatus">{{ $t('globals.terms.none') }}</SelectItem>
                          <SelectItem
                            v-for="status in statuses"
                            :key="status.id"
                            :value="status.name"
                          >
                            {{ status.name }}
                          </SelectItem>
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                  </FormControl>
                  <FormDescription>
                    {{ $t('admin.integrations.inbound.openedStatus.description') }}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              </FormField>
            </FormGrid>

            <div class="space-y-3">
              <div class="flex items-center justify-between gap-3">
                <div class="flex items-center gap-1.5">
                  <Label>{{ $t('admin.integrations.statusMap') }}</Label>
                  <Tooltip>
                    <TooltipTrigger as-child>
                      <button
                        type="button"
                        class="text-muted-foreground hover:text-foreground"
                        :aria-label="$t('admin.integrations.statusMap')"
                      >
                        <Info class="size-3.5" aria-hidden="true" />
                      </button>
                    </TooltipTrigger>
                    <TooltipContent>{{ $t('admin.integrations.statusMap.hint') }}</TooltipContent>
                  </Tooltip>
                </div>
                <Button type="button" variant="outline" size="sm" @click="addStatusRule">
                  {{ $t('admin.integrations.statusMap.add') }}
                </Button>
              </div>

              <div
                v-if="statusMapRows.length"
                class="overflow-hidden rounded-md border border-border"
              >
                <div
                  class="hidden border-b border-border bg-muted/30 px-3 py-2 text-xs font-medium text-muted-foreground md:grid md:grid-cols-[minmax(0,10rem)_minmax(0,1fr)_minmax(0,12rem)_auto] md:gap-2"
                >
                  <span>{{ $t('admin.integrations.statusMap.state') }}</span>
                  <span>{{ $t('admin.integrations.statusMap.label') }}</span>
                  <span>{{ $t('admin.integrations.statusMap.status') }}</span>
                  <span></span>
                </div>
                <div
                  v-for="(rule, index) in statusMapRows"
                  :key="index"
                  class="grid gap-2 border-b border-border p-3 last:border-b-0 md:grid-cols-[minmax(0,10rem)_minmax(0,1fr)_minmax(0,12rem)_auto]"
                >
                  <FormField
                    v-slot="{ value, handleChange }"
                    :name="`status_map[${index}].state`"
                  >
                    <FormItem>
                      <FormLabel class="md:sr-only">
                        {{ $t('admin.integrations.statusMap.state') }}
                      </FormLabel>
                      <FormControl>
                        <Select
                          :model-value="value || anyIssueState"
                          @update:model-value="
                            (selected) =>
                              handleChange(selected === anyIssueState ? '' : selected)
                          "
                        >
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              <SelectItem :value="anyIssueState">
                                {{ $t('admin.integrations.statusMap.state.any') }}
                              </SelectItem>
                              <SelectItem value="open">
                                {{ $t('admin.integrations.statusMap.state.open') }}
                              </SelectItem>
                              <SelectItem value="closed">
                                {{ $t('admin.integrations.statusMap.state.closed') }}
                              </SelectItem>
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-slot="{ componentField }"
                    :name="`status_map[${index}].label`"
                  >
                    <FormItem>
                      <FormLabel class="md:sr-only">
                        {{ $t('admin.integrations.statusMap.label') }}
                      </FormLabel>
                      <FormControl>
                        <Input type="text" placeholder="in progress" v-bind="componentField" />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-slot="{ componentField }"
                    :name="`status_map[${index}].status`"
                  >
                    <FormItem>
                      <FormLabel class="md:sr-only">
                        {{ $t('admin.integrations.statusMap.status') }}
                      </FormLabel>
                      <FormControl>
                        <Select v-bind="componentField">
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              <SelectItem
                                v-for="status in statuses"
                                :key="status.id"
                                :value="status.name"
                              >
                                {{ status.name }}
                              </SelectItem>
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <div class="flex items-end md:justify-end">
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      @click="removeStatusRule(index)"
                    >
                      {{ $t('admin.integrations.statusMap.remove') }}
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="space-y-4 border-t border-border pt-5">
            <h6 class="text-sm font-semibold text-foreground">
              {{ $t('admin.integrations.inbound.group.behavior') }}
            </h6>
            <FormGrid class="settings-grid">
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

              <FormField v-slot="{ componentField, handleChange }" name="baseline_on_first_run">
                <FormItem>
                  <SwitchField
                    :title="$t('admin.integrations.inbound.baselineOnFirstRun')"
                    :description="$t('admin.integrations.inbound.baselineOnFirstRun.description')"
                    :checked="componentField.modelValue"
                    @update:checked="handleChange"
                  />
                  <FormMessage />
                </FormItem>
              </FormField>
            </FormGrid>
          </div>

          <div class="space-y-4 border-t border-border pt-5">
            <h6 class="text-sm font-semibold text-foreground">
              {{ $t('admin.integrations.inbound.group.scope') }}
            </h6>
            <FormGrid class="settings-grid">
              <FormField v-slot="{ componentField, handleChange }" name="inbound_labels">
                <FormItem>
                  <FormLabel>{{ $t('admin.integrations.inbound.labels') }}</FormLabel>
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
                      <TagsInputInput placeholder="bug" />
                    </TagsInput>
                  </FormControl>
                  <FormDescription>
                    {{ $t('admin.integrations.inbound.labels.description') }}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              </FormField>

              <FormField v-slot="{ componentField, handleChange }" name="tags">
                <FormItem>
                  <FormLabel>{{ $t('admin.integrations.inbound.tags') }}</FormLabel>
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
                    {{ $t('admin.integrations.inbound.tags.description') }}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              </FormField>

              <template v-if="provider === 'gitlab'">
                <FormField
                  v-slot="{ componentField, handleChange }"
                  name="projects"
                >
                  <FormItem class="col-span-full">
                    <FormLabel>{{ $t('admin.integrations.sync.projects') }}</FormLabel>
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
                      {{ $t('admin.integrations.sync.projects.description') }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>
              </template>

              <template v-else>
                <FormField
                  v-slot="{ componentField, handleChange }"
                  name="repositories"
                >
                  <FormItem class="col-span-full">
                    <FormLabel>{{ $t('admin.integrations.sync.repositories') }}</FormLabel>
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
                        <TagsInputInput :placeholder="repositoriesPlaceholder" />
                      </TagsInput>
                    </FormControl>
                    <FormDescription>
                      {{
                        provider === 'scion'
                          ? $t('admin.integrations.scion.repositories.description')
                          : $t('admin.integrations.sync.repositories.description')
                      }}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                </FormField>
              </template>
            </FormGrid>
          </div>
        </div>

        <div
          v-else
          id="outboundBlock"
          class="ml-4 space-y-5 rounded-md border border-border bg-muted p-4"
        >
          <div>
            <h5 class="ui-subheading">{{ $t('admin.integrations.direction.outbound') }}</h5>
            <p class="ui-description mt-1">
              {{ $t('admin.integrations.direction.outbound.description') }}
            </p>
          </div>
          <div class="space-y-1">
            <Label>{{ $t('admin.integrations.outbound.rules') }}</Label>
            <p class="ui-description">
              {{ $t('admin.integrations.outbound.rules.description') }}
            </p>
          </div>

          <div class="space-y-4" data-testid="outbound-rule-list">
            <div
              v-for="(rule, index) in outboundRules"
              :key="index"
              data-testid="outbound-rule"
              class="rounded-md border border-border p-4"
            >
              <div
                class="flex items-center justify-between gap-2"
                :class="{ 'mb-4': isOutboundRuleExpanded(index) }"
              >
                <button
                  type="button"
                  class="flex min-w-0 flex-1 items-center gap-2 text-left"
                  :aria-expanded="isOutboundRuleExpanded(index)"
                  data-testid="toggle-outbound-rule"
                  @click="toggleOutboundRule(index)"
                >
                  <ChevronRight
                    class="size-4 shrink-0 text-muted-foreground transition-transform"
                    :class="{ 'rotate-90': isOutboundRuleExpanded(index) }"
                    aria-hidden="true"
                  />
                  <span class="cursor-pointer text-[13px] font-semibold leading-none">
                    {{ $t('admin.integrations.rules.card', { number: index + 1 }) }}
                  </span>
                </button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  data-testid="remove-outbound-rule"
                  @click="removeOutboundRule(index)"
                >
                  {{ $t('admin.integrations.rules.remove') }}
                </Button>
              </div>

              <template v-if="isOutboundRuleExpanded(index)">
                <p class="text-sm font-medium">
                  {{ $t('admin.integrations.rules.trigger') }}
                </p>
                <FormGrid class="settings-grid">
                  <FormField
                    v-slot="{ componentField, handleChange }"
                    :name="`outbound_rules[${index}].trigger.tags`"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.outbound.trigger.tags') }}</FormLabel>
                      <FormControl>
                        <SelectTagCombobox
                          multiple
                          :model-value="componentField.modelValue || []"
                          @update:model-value="handleChange"
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-slot="{ value, handleChange }"
                    :name="`outbound_rules[${index}].trigger.statuses`"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.outbound.trigger.statuses') }}</FormLabel>
                      <div class="flex flex-wrap gap-x-4 gap-y-2">
                        <label
                          v-for="status in statuses"
                          :key="status.id"
                          class="flex items-center gap-2 text-sm"
                        >
                          <Checkbox
                            :checked="(value || []).includes(status.name)"
                            @update:checked="
                              (checked) =>
                                handleChange(
                                  toggleValue(value || [], status.name, checked)
                                )
                            "
                          />
                          {{ status.name }}
                        </label>
                      </div>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-slot="{ value, handleChange }"
                    :name="`outbound_rules[${index}].trigger.priorities`"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.outbound.trigger.priorities') }}</FormLabel>
                      <div class="flex flex-wrap gap-x-4 gap-y-2">
                        <label
                          v-for="priority in priorities"
                          :key="priority.id"
                          class="flex items-center gap-2 text-sm"
                        >
                          <Checkbox
                            :checked="(value || []).includes(priority.name)"
                            @update:checked="
                              (checked) =>
                                handleChange(
                                  toggleValue(value || [], priority.name, checked)
                                )
                            "
                          />
                          {{ priority.name }}
                        </label>
                      </div>
                      <FormMessage />
                    </FormItem>
                  </FormField>
                </FormGrid>

                <p class="mt-4 border-t border-border pt-4 text-sm font-medium">
                  {{ $t('admin.integrations.rules.actions') }}
                </p>
                <FormGrid class="settings-grid">
                  <FormField
                    v-slot="{ componentField, handleChange }"
                    :name="`outbound_rules[${index}].labels`"
                  >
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

                  <FormField
                    v-slot="{ componentField }"
                    :name="`outbound_rules[${index}].target`"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.outbound.target') }}</FormLabel>
                      <FormControl>
                        <Input
                          type="text"
                          :placeholder="outboundTargetPlaceholder"
                          v-bind="componentField"
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-slot="{ componentField }"
                    :name="`outbound_rules[${index}].sla_warn_mode`"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.outbound.slaWarnMode') }}</FormLabel>
                      <FormControl>
                        <Select v-bind="componentField">
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              <SelectItem value="fixed">
                                {{ $t('admin.integrations.outbound.slaWarnMode.fixed') }}
                              </SelectItem>
                              <SelectItem value="auto">
                                {{ $t('admin.integrations.outbound.slaWarnMode.auto') }}
                              </SelectItem>
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>

                  <FormField
                    v-if="outboundRules[index].sla_warn_mode === 'fixed'"
                    v-slot="{ componentField }"
                    :name="`outbound_rules[${index}].sla_warn_before`"
                  >
                    <FormItem>
                      <FormLabel>{{ $t('admin.integrations.outbound.slaWarnBefore') }}</FormLabel>
                      <FormControl>
                        <Input type="text" placeholder="30m" v-bind="componentField" />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  </FormField>
                </FormGrid>
              </template>
            </div>

            <Button
              type="button"
              variant="outline"
              data-testid="add-outbound-rule"
              @click="addOutboundRule"
            >
              {{ $t('admin.integrations.rules.add') }}
            </Button>
          </div>
        </div>

        <FormGrid class="settings-grid">
          <FormField v-slot="{ componentField, handleChange }" name="sync_comments">
            <FormItem>
              <SwitchField
                :title="$t('admin.integrations.inbound.syncComments')"
                :description="$t('admin.integrations.inbound.syncComments.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField
            v-if="provider === 'scion'"
            v-slot="{ componentField, handleChange }"
            name="sync_replies"
          >
            <FormItem>
              <SwitchField
                :title="$t('admin.integrations.scion.syncReplies')"
                :description="$t('admin.integrations.scion.syncReplies.description')"
                :checked="componentField.modelValue"
                @update:checked="handleChange"
              />
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField
            v-if="provider === 'scion'"
            v-slot="{ componentField }"
            name="reply_mode"
          >
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.scion.replyMode') }}</FormLabel>
              <FormControl>
                <Select v-bind="componentField">
                  <SelectTrigger>
                    <SelectValue>
                      {{ $t(`admin.integrations.scion.replyMode.${replyMode}`) }}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value="immediate">
                        <div class="flex flex-col">
                          <span>{{ $t('admin.integrations.scion.replyMode.immediate') }}</span>
                          <span class="text-xs text-muted-foreground">
                            {{
                              $t('admin.integrations.scion.replyMode.immediate.description')
                            }}
                          </span>
                        </div>
                      </SelectItem>
                      <SelectItem value="manual">
                        <div class="flex flex-col">
                          <span>{{ $t('admin.integrations.scion.replyMode.manual') }}</span>
                          <span class="text-xs text-muted-foreground">
                            {{ $t('admin.integrations.scion.replyMode.manual.description') }}
                          </span>
                        </div>
                      </SelectItem>
                      <SelectItem value="digest">
                        <div class="flex flex-col">
                          <span>{{ $t('admin.integrations.scion.replyMode.digest') }}</span>
                          <span class="text-xs text-muted-foreground">
                            {{ $t('admin.integrations.scion.replyMode.digest.description') }}
                          </span>
                        </div>
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </FormControl>
              <FormDescription>
                {{ $t('admin.integrations.scion.replyMode.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>

          <FormField v-else v-slot="{ componentField, handleChange }" name="mail_customer">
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

        <div
          v-if="provider === 'scion' && form.values.reply_mode === 'digest'"
          id="digestPanel"
          data-testid="scion-digest-config"
          class="ml-4 space-y-5 rounded-md border border-border bg-muted p-4"
        >
          <div class="flex flex-wrap items-center gap-2">
            <h5 class="ui-subheading">{{ $t('admin.integrations.scion.digest.title') }}</h5>
            <Tooltip>
              <TooltipTrigger as-child>
                <button
                  type="button"
                  class="text-muted-foreground hover:text-foreground"
                  :aria-label="$t('admin.integrations.scion.digest.rulesInfo')"
                >
                  <Info class="size-3.5" aria-hidden="true" />
                </button>
              </TooltipTrigger>
              <TooltipContent>
                <p>{{ $t('admin.integrations.scion.digest.anyTrigger.priority') }}</p>
                <p>{{ $t('admin.integrations.scion.digest.anyTrigger.syncNote') }}</p>
              </TooltipContent>
            </Tooltip>
          </div>

          <FormField v-slot="{ errorMessage }" name="digest">
            <p v-if="errorMessage" class="text-sm text-destructive">{{ errorMessage }}</p>
          </FormField>

          <div
            class="flex items-start gap-2 rounded-md border border-warning/30 bg-warning-soft px-3 py-2.5 text-sm text-warning"
          >
            <svg
              width="15"
              height="15"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
              class="mt-0.5 shrink-0"
              aria-hidden="true"
            >
              <path
                d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z"
              />
              <path d="M12 9v4" />
              <path d="M12 17h.01" />
            </svg>
            <span>{{ $t('admin.integrations.scion.digest.description') }}</span>
          </div>

          <div
            class="rounded-md border p-3"
            :class="
              digestTriggerSummary.length
                ? 'border-border bg-surface-2'
                : 'border-destructive/40 bg-danger-soft'
            "
            data-testid="digest-trigger-summary"
          >
            <p class="ui-description">
              {{ $t('admin.integrations.scion.digest.anyTrigger') }}
            </p>
            <div
              v-if="digestTriggerSummary.length"
              class="mt-2 flex flex-wrap items-center gap-2"
            >
              <template v-for="(trigger, index) in digestTriggerSummary" :key="trigger">
                <span
                  v-if="index > 0"
                  class="text-xs font-medium uppercase text-muted-foreground"
                >
                  {{ $t('admin.integrations.scion.digest.or') }}
                </span>
                <span
                  class="inline-flex items-center gap-1.5 rounded-full border border-border bg-background px-2.5 py-1 text-xs font-medium"
                >
                  <span class="size-1.5 rounded-full bg-primary" />
                  <span>{{ trigger }}</span>
                </span>
              </template>
            </div>
            <p
              v-else
              class="mt-2 flex items-start gap-2 text-sm text-destructive"
              data-testid="digest-summary-error"
            >
              <svg
                width="15"
                height="15"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-linecap="round"
                stroke-linejoin="round"
                class="mt-0.5 shrink-0"
                aria-hidden="true"
              >
                <circle cx="12" cy="12" r="10" />
                <path d="M12 8v4" />
                <path d="M12 16h.01" />
              </svg>
              <span>
                {{ $t('admin.integrations.scion.digest.summary.none') }} —
                {{ $t('admin.integrations.scion.digest.summary.noneHint') }}
              </span>
            </p>
          </div>

          <div class="flex flex-wrap items-baseline justify-between gap-2">
            <h5 class="ui-subheading">
              {{ $t('admin.integrations.scion.digest.triggers') }}
            </h5>
            <span class="text-xs text-muted-foreground">
              {{ $t('admin.integrations.scion.digest.zeroHint') }}
            </span>
          </div>

          <FormGrid
            compact
            data-testid="digest-section-auto"
            role="group"
            :aria-label="$t('admin.integrations.scion.digest.section.auto')"
          >
            <FormField v-slot="{ componentField }" name="digest.silence_minutes">
              <FormItem>
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.silenceMinutes') }}
                </FormLabel>
                <div class="flex items-center gap-2">
                  <FormControl>
                    <Input type="number" min="0" v-bind="componentField" />
                  </FormControl>
                  <span class="shrink-0 text-sm text-muted-foreground">
                    {{ $t('admin.integrations.scion.digest.minutes') }}
                  </span>
                  <Badge
                    v-if="isDigestNumberOff(componentField.modelValue)"
                    variant="secondary"
                    class="shrink-0 text-xs"
                    data-testid="digest-silence-off"
                  >
                    {{ $t('admin.integrations.scion.digest.off') }}
                  </Badge>
                </div>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField }" name="digest.max_wait_minutes">
              <FormItem>
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.maxWaitMinutes') }}
                </FormLabel>
                <div class="flex items-center gap-2">
                  <FormControl>
                    <Input type="number" min="0" v-bind="componentField" />
                  </FormControl>
                  <span class="shrink-0 text-sm text-muted-foreground">
                    {{ $t('admin.integrations.scion.digest.minutes') }}
                  </span>
                  <Badge
                    v-if="isDigestNumberOff(componentField.modelValue)"
                    variant="secondary"
                    class="shrink-0 text-xs"
                    data-testid="digest-max-wait-off"
                  >
                    {{ $t('admin.integrations.scion.digest.off') }}
                  </Badge>
                </div>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField }" name="digest.max_comments">
              <FormItem>
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.maxComments') }}
                </FormLabel>
                <div class="flex items-center gap-2">
                  <FormControl>
                    <Input type="number" min="0" v-bind="componentField" />
                  </FormControl>
                  <span class="shrink-0 text-sm text-muted-foreground">
                    {{ $t('admin.integrations.scion.digest.commentsUnit') }}
                  </span>
                  <Badge
                    v-if="isDigestNumberOff(componentField.modelValue)"
                    variant="secondary"
                    class="shrink-0 text-xs"
                    data-testid="digest-max-comments-off"
                  >
                    {{ $t('admin.integrations.scion.digest.off') }}
                  </Badge>
                </div>
                <FormMessage />
              </FormItem>
            </FormField>
          </FormGrid>

          <div class="flex items-center gap-3">
            <div class="h-px flex-1 bg-border" />
            <span
              class="rounded-full border border-border bg-muted px-2.5 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground"
              data-testid="digest-or"
            >
              {{ $t('admin.integrations.scion.digest.or') }}
            </span>
            <div class="h-px flex-1 bg-border" />
          </div>

          <FormGrid
            class="settings-grid"
            data-testid="digest-section-events"
            role="group"
            :aria-label="$t('admin.integrations.scion.digest.section.events')"
          >
            <FormField
              v-slot="{ componentField, handleChange }"
              name="digest.flush_on_close"
            >
              <FormItem data-testid="digest-flush-on-close">
                <SwitchField
                  :title="$t('admin.integrations.scion.digest.flushOnClose')"
                  :description="$t('admin.integrations.scion.digest.flushOnClose.description')"
                  :checked="Boolean(componentField.modelValue)"
                  @update:checked="handleChange"
                />
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField
              v-slot="{ componentField, handleChange }"
              name="digest.flush_on_reopen"
            >
              <FormItem data-testid="digest-flush-on-reopen">
                <SwitchField
                  :title="$t('admin.integrations.scion.digest.flushOnReopen')"
                  :description="$t('admin.integrations.scion.digest.flushOnReopen.description')"
                  :checked="Boolean(componentField.modelValue)"
                  @update:checked="handleChange"
                />
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField
              v-slot="{ componentField, handleChange }"
              name="digest.flush_labels"
            >
              <FormItem class="col-span-full">
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.flushLabels') }}
                </FormLabel>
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
                      :placeholder="
                        $t('admin.integrations.scion.digest.flushLabels.placeholder')
                      "
                    />
                  </TagsInput>
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.scion.digest.flushLabels.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>
          </FormGrid>

          <h5 class="ui-subheading">
            {{ $t('admin.integrations.scion.digest.section.content') }}
          </h5>
          <FormGrid class="settings-grid" data-testid="digest-section-content">
            <FormField v-slot="{ componentField }" name="digest.summary_mode">
              <FormItem>
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.summaryMode') }}
                </FormLabel>
                <FormControl>
                  <Select v-bind="componentField">
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem value="template">
                          {{ $t('admin.integrations.scion.digest.summaryMode.template') }}
                        </SelectItem>
                        <SelectItem value="ai">
                          {{ $t('admin.integrations.scion.digest.summaryMode.ai') }}
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.scion.digest.summaryMode.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField
              v-if="form.values.digest && form.values.digest.summary_mode === 'ai'"
              v-slot="{ componentField }"
              name="digest.ai_provider_id"
            >
              <FormItem>
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.aiProvider') }}
                </FormLabel>
                <FormControl>
                  <Select v-bind="componentField">
                    <SelectTrigger>
                      <SelectValue :placeholder="$t('globals.terms.none')" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        <SelectItem :value="0">
                          {{ $t('globals.terms.none') }}
                        </SelectItem>
                        <SelectItem
                          v-for="aiProvider in aiProviders"
                          :key="aiProvider.id"
                          :value="aiProvider.id"
                        >
                          {{ aiProvider.name }}
                        </SelectItem>
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                </FormControl>
                <FormDescription>
                  {{
                    aiProviders.length
                      ? $t('admin.integrations.scion.digest.aiProvider.description')
                      : $t('admin.integrations.scion.digest.aiProvider.noProvider')
                  }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField
              v-if="form.values.digest && form.values.digest.summary_mode === 'ai'"
              v-slot="{ componentField }"
              name="digest.summary_prompt"
            >
              <FormItem class="col-span-full">
                <FormLabel>
                  {{ $t('admin.integrations.scion.digest.summaryPrompt') }}
                </FormLabel>
                <FormControl>
                  <Textarea rows="4" v-bind="componentField" />
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.scion.digest.summaryPrompt.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>

            <FormField v-slot="{ componentField }" name="digest.template">
              <FormItem class="col-span-full">
                <FormLabel>{{ $t('admin.integrations.scion.digest.template') }}</FormLabel>
                <FormControl>
                  <Textarea
                    rows="5"
                    class="font-mono text-xs"
                    :placeholder="$t('admin.integrations.scion.digest.template.placeholder')"
                    v-bind="componentField"
                  />
                </FormControl>
                <FormDescription>
                  {{ $t('admin.integrations.scion.digest.template.description') }}
                </FormDescription>
                <FormMessage />
              </FormItem>
            </FormField>
          </FormGrid>
        </div>
      </div>
    </section>

    <section class="rounded-md border border-border bg-card">
      <div class="border-b border-border bg-muted/30 px-5 py-3">
        <h4 class="ui-subheading">{{ $t('admin.integrations.redaction') }}</h4>
        <p class="ui-description mt-1">
          {{ $t('admin.integrations.redaction.description') }}
        </p>
      </div>
      <div class="space-y-5 p-5">
        <FormGrid class="settings-grid">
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

          <FormField
            v-if="form.values.redaction_enabled"
            v-slot="{ componentField }"
            name="redaction_mode"
          >
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.redaction.mode') }}</FormLabel>
              <FormControl>
                <Select v-bind="componentField">
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value="terms">
                        {{ $t('admin.integrations.redaction.mode.terms') }}
                      </SelectItem>
                      <SelectItem value="ai">
                        {{ $t('admin.integrations.redaction.mode.ai') }}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </FormControl>
              <FormDescription v-if="form.values.redaction_mode === 'ai'">
                {{ $t('admin.integrations.redaction.mode.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>

        <div v-if="form.values.redaction_enabled" class="space-y-3">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div>
              <div class="flex items-center gap-1.5">
                <Label>{{ $t('admin.integrations.redaction.rules') }}</Label>
                <Tooltip>
                  <TooltipTrigger as-child>
                    <button
                      type="button"
                      class="text-muted-foreground hover:text-foreground"
                      :aria-label="$t('admin.integrations.redaction.rules.replacement')"
                    >
                      <Info class="size-3.5" aria-hidden="true" />
                    </button>
                  </TooltipTrigger>
                  <TooltipContent>
                    {{ $t('admin.integrations.redaction.rules.replacement.description') }}
                  </TooltipContent>
                </Tooltip>
              </div>
              <p class="ui-description">
                {{ $t('admin.integrations.redaction.rules.description') }}
              </p>
            </div>
            <div class="flex items-center gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                data-testid="add-redaction-rule"
                @click="addRedactionRule"
              >
                {{ $t('admin.integrations.redaction.rules.add') }}
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                :disabled="!defaultRedactionRules.length"
                data-testid="reset-redaction-rules"
                @click="resetRulesDialogOpen = true"
              >
                {{ $t('admin.integrations.redaction.rules.reset') }}
              </Button>
            </div>
          </div>

          <FormField v-slot="{ errorMessage }" name="redaction_rules">
            <p v-if="errorMessage" class="text-sm text-destructive">{{ errorMessage }}</p>
          </FormField>

          <div
            v-if="redactionRules.length"
            class="overflow-hidden rounded-md border border-border"
          >
            <div
              class="hidden border-b border-border bg-muted/30 px-3 py-2 text-xs font-medium text-muted-foreground md:grid md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,8rem)_auto] md:gap-2"
            >
              <span>{{ $t('admin.integrations.redaction.rules.pattern') }}</span>
              <span>{{ $t('admin.integrations.redaction.rules.replacement') }}</span>
              <span>{{ $t('admin.integrations.redaction.rules.enabled') }}</span>
              <span></span>
            </div>

            <div
              v-for="(rule, index) in redactionRules"
              :key="index"
              data-testid="redaction-rule"
              class="grid gap-2 border-b border-border p-3 last:border-b-0 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,8rem)_auto]"
            >
              <FormField
                v-slot="{ componentField }"
                :name="`redaction_rules[${index}].pattern`"
              >
                <FormItem>
                  <FormLabel class="md:sr-only">
                    {{ $t('admin.integrations.redaction.rules.pattern') }}
                  </FormLabel>
                  <FormControl>
                    <Input type="text" class="font-mono text-xs" v-bind="componentField" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              </FormField>

              <FormField
                v-slot="{ componentField }"
                :name="`redaction_rules[${index}].replacement`"
              >
                <FormItem>
                  <FormLabel class="md:sr-only">
                    {{ $t('admin.integrations.redaction.rules.replacement') }}
                  </FormLabel>
                  <FormControl>
                    <Input type="text" class="font-mono text-xs" v-bind="componentField" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              </FormField>

              <FormField
                v-slot="{ componentField, handleChange }"
                :name="`redaction_rules[${index}].enabled`"
              >
                <FormItem>
                  <FormLabel
                    :id="`${redactionRuleLabelId}-${index}`"
                    class="md:sr-only"
                  >
                    {{ $t('admin.integrations.redaction.rules.enabled') }}
                  </FormLabel>
                  <Switch
                    :checked="Boolean(componentField.modelValue)"
                    :aria-labelledby="`${redactionRuleLabelId}-${index}`"
                    @update:checked="handleChange"
                  />
                  <FormMessage />
                </FormItem>
              </FormField>

              <div class="flex items-end md:justify-end">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  data-testid="remove-redaction-rule"
                  @click="removeRedactionRule(index)"
                >
                  {{ $t('admin.integrations.redaction.rules.remove') }}
                </Button>
              </div>
            </div>
          </div>

          <p v-if="enabledRedactionRuleCount === 0" class="text-sm text-muted-foreground">
            {{ $t('admin.integrations.redaction.rules.empty') }}
          </p>
        </div>

        <FormGrid
          v-if="form.values.redaction_enabled && form.values.redaction_mode === 'terms'"
          class="settings-grid"
        >
          <FormField
            v-slot="{ componentField, handleChange }"
            name="redaction_terms"
          >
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
        </FormGrid>

        <FormGrid
          v-if="form.values.redaction_enabled && form.values.redaction_mode === 'ai'"
          class="settings-grid"
        >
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
                        v-for="aiProvider in aiProviders"
                        :key="aiProvider.id"
                        :value="aiProvider.id"
                      >
                        {{ aiProvider.name }}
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

          <FormField v-slot="{ componentField }" name="redaction_prompt">
            <FormItem>
              <FormLabel>{{ $t('admin.integrations.redaction.prompt') }}</FormLabel>
              <FormControl>
                <Textarea rows="4" v-bind="componentField" />
              </FormControl>
              <FormDescription>
                {{ $t('admin.integrations.redaction.prompt.description') }}
              </FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
        </FormGrid>
      </div>
    </section>

    <AlertDialog :open="resetRulesDialogOpen" @update:open="resetRulesDialogOpen = $event">
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {{ $t('admin.integrations.redaction.rules.reset.title') }}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {{ $t('admin.integrations.redaction.rules.reset.description') }}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{{ $t('globals.messages.cancel') }}</AlertDialogCancel>
          <AlertDialogAction
            data-testid="confirm-reset-redaction-rules"
            @click="resetRedactionRules"
          >
            {{ $t('admin.integrations.redaction.rules.reset') }}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>

    <div class="border-t border-border pt-4">
      <slot name="footer"></slot>
    </div>
  </form>
</template>

<script setup>
import { computed, ref, toValue, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Info } from 'lucide-vue-next'
import FormGrid from '@shared-ui/components/FormGrid.vue'
import SwitchField from '@shared-ui/components/SwitchField.vue'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle
} from '@shared-ui/components/ui/alert-dialog'
import { Badge } from '@shared-ui/components/ui/badge'
import { Button } from '@shared-ui/components/ui/button'
import { Checkbox } from '@shared-ui/components/ui/checkbox'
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
import { Switch } from '@shared-ui/components/ui/switch'
import { Textarea } from '@shared-ui/components/ui/textarea'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue
} from '@shared-ui/components/ui/select'
import { Tooltip, TooltipContent, TooltipTrigger } from '@shared-ui/components/ui/tooltip'
import {
  TagsInput,
  TagsInputInput,
  TagsInputItem,
  TagsInputItemDelete,
  TagsInputItemText
} from '@shared-ui/components/ui/tags-input'
import CopyButton from '@/components/button/CopyButton.vue'
import SelectTagCombobox from '@/components/combobox/SelectTagCombobox.vue'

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
  defaultRedactionRules: {
    type: Array,
    default: () => []
  },
  statuses: {
    type: Array,
    default: () => []
  },
  priorities: {
    type: Array,
    default: () => []
  },
  webhookUrl: {
    type: String,
    default: ''
  },
  webhookSecret: {
    type: String,
    default: ''
  },
  directionAmbiguous: {
    type: Boolean,
    default: false
  }
})

const { t } = useI18n()

const enabledLabelId = useId()
const redactionRuleLabelId = useId()
const webhookUrlId = useId()
const webhookSecretId = useId()
const maskedWebhookSecret = computed(() =>
  props.webhookSecret ? '\u2022'.repeat(16) : ''
)

// Radix selects reject an empty string, so "no status" is sentinelled and
// translated back to the empty value the API expects.
const noStatus = '__none__'
const anyIssueState = '__any__'
const resetRulesDialogOpen = ref(false)
const expandedOutboundRules = ref(new Set())
const isOutboundRuleExpanded = (index) => expandedOutboundRules.value.has(index)

const hasValidationError = (value) => {
  if (!value) return false
  if (typeof value === 'string') return true
  if (Array.isArray(value)) return value.some(hasValidationError)
  if (typeof value === 'object') return Object.values(value).some(hasValidationError)
  return false
}

const outboundRuleErrorIndexes = (errors) => {
  if (!errors || typeof errors !== 'object') return []
  const indexes = new Set()
  for (const [key, message] of Object.entries(errors)) {
    if (!hasValidationError(message)) continue
    const match = /^outbound_rules(?:\[(\d+)\]|\.(\d+))/.exec(key)
    if (match) indexes.add(Number(match[1] ?? match[2]))
  }
  if (errors.outbound_rules && typeof errors.outbound_rules === 'object') {
    for (const [index, ruleErrors] of Object.entries(errors.outbound_rules)) {
      const ruleIndex = Number(index)
      if (Number.isInteger(ruleIndex) && hasValidationError(ruleErrors)) indexes.add(ruleIndex)
    }
  }
  return [...indexes]
}

watch(
  () => toValue(props.form.errors),
  (errors) => {
    const errorIndexes = outboundRuleErrorIndexes(errors)
    if (!errorIndexes.length) return
    const next = new Set(expandedOutboundRules.value)
    for (const index of errorIndexes) next.add(index)
    if (next.size !== expandedOutboundRules.value.size) {
      expandedOutboundRules.value = next
    }
  },
  { deep: true, immediate: true }
)

const toggleOutboundRule = (index) => {
  const next = new Set(expandedOutboundRules.value)
  if (next.has(index)) {
    next.delete(index)
  } else {
    next.add(index)
  }
  expandedOutboundRules.value = next
}

const direction = computed(() => props.form.values.sync_direction || 'inbound')
const replyMode = computed(() => props.form.values.reply_mode || 'immediate')
const statusMapRows = computed(() => props.form.values.status_map || [])
const redactionRules = computed(() => props.form.values.redaction_rules || [])
const outboundRules = computed(() => props.form.values.outbound_rules || [])
const enabledRedactionRuleCount = computed(
  () => redactionRules.value.filter((rule) => rule.enabled).length
)
const digestTriggerSummary = computed(() => {
  const digest = props.form.values.digest || {}
  const triggers = []
  if (Number(digest.silence_minutes) > 0) {
    triggers.push(
      t('admin.integrations.scion.digest.summary.silence', { n: digest.silence_minutes })
    )
  }
  if (Number(digest.max_wait_minutes) > 0) {
    triggers.push(
      t('admin.integrations.scion.digest.summary.maxWait', { n: digest.max_wait_minutes })
    )
  }
  if (Number(digest.max_comments) > 0) {
    triggers.push(
      t('admin.integrations.scion.digest.summary.maxComments', { n: digest.max_comments })
    )
  }
  if (digest.flush_on_close) {
    triggers.push(t('admin.integrations.scion.digest.summary.close'))
  }
  if (digest.flush_on_reopen) {
    triggers.push(t('admin.integrations.scion.digest.summary.reopen'))
  }
  const labels = (digest.flush_labels || []).map((label) => label.trim()).filter(Boolean)
  if (labels.length) {
    triggers.push(
      t('admin.integrations.scion.digest.summary.label', { labels: labels.join(', ') })
    )
  }
  return triggers
})
const isDigestNumberOff = (value) => Number(value) === 0
const scionScopePlaceholder = 'namespace/repo or orgs/org'
const outboundTargetPlaceholder = computed(() => {
  if (props.provider === 'gitlab') return 'group/project'
  if (props.provider === 'scion') return scionScopePlaceholder
  return 'owner/repo'
})
const repositoriesPlaceholder = computed(() =>
  props.provider === 'scion' ? scionScopePlaceholder : 'owner/repo'
)
const baseURLPlaceholder = computed(() => {
  if (props.provider === 'gitlab') return 'https://gitlab.example.com'
  if (props.provider === 'scion') return 'https://scion.example.com'
  return 'https://api.github.com'
})

const tokenPlaceholder = computed(() =>
  props.hasToken
    ? t('admin.integrations.token.description')
    : t('admin.integrations.tokenPlaceholder')
)

const addStatusRule = () => {
  props.form.setFieldValue('status_map', [
    ...statusMapRows.value,
    { state: '', label: '', status: '' }
  ])
}

const removeStatusRule = (index) => {
  props.form.setFieldValue(
    'status_map',
    statusMapRows.value.filter((_, ruleIndex) => ruleIndex !== index)
  )
}

const addRedactionRule = () => {
  props.form.setFieldValue('redaction_rules', [
    ...redactionRules.value,
    { pattern: '', replacement: '', enabled: true }
  ])
}

const removeRedactionRule = (index) => {
  props.form.setFieldValue(
    'redaction_rules',
    redactionRules.value.filter((_, ruleIndex) => ruleIndex !== index)
  )
}

const addOutboundRule = () => {
  props.form.setFieldValue('outbound_rules', [
    ...outboundRules.value,
    {
      trigger: { tags: [], statuses: [], priorities: [] },
      target: '',
      labels: [],
      sla_warn_mode: 'fixed',
      sla_warn_before: '30m'
    }
  ])
}

const removeOutboundRule = (index) => {
  const nextExpanded = new Set()
  for (const expandedIndex of expandedOutboundRules.value) {
    if (expandedIndex < index) nextExpanded.add(expandedIndex)
    if (expandedIndex > index) nextExpanded.add(expandedIndex - 1)
  }
  expandedOutboundRules.value = nextExpanded
  props.form.setFieldValue(
    'outbound_rules',
    outboundRules.value.filter((_, ruleIndex) => ruleIndex !== index)
  )
}

const resetRedactionRules = () => {
  resetRulesDialogOpen.value = false
  if (!props.defaultRedactionRules.length) return
  props.form.setFieldValue(
    'redaction_rules',
    props.defaultRedactionRules.map((rule) => ({ ...rule }))
  )
}

const toggleValue = (values, value, checked) => {
  if (checked) {
    return values.includes(value) ? values : [...values, value]
  }
  return values.filter((item) => item !== value)
}
</script>

<style scoped>
.integration-form {
  container-type: inline-size;
}

.settings-grid.form-grid {
  grid-template-columns: minmax(0, 1fr);
}

@container (min-width: 32rem) {
  .settings-grid.form-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
