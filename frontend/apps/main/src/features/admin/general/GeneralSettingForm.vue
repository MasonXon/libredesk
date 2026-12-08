<template>
  <div class="settings-page">
    <div class="page-title-bar">
      <div class="page-title-group">
        <h1>Settings</h1>
        <p>Manage your workspace defaults and agent notifications.</p>
      </div>
    </div>

    <div class="page-shell-layout">
      <aside class="settings-side" aria-label="Settings sections">
        <div class="panel-head"><h2>Sections</h2></div>
        <nav class="settings-nav" aria-label="Settings sections">
          <button
            v-for="section in sections"
            :key="section"
            type="button"
            :aria-current="activeSection === section ? 'true' : undefined"
            @click="activeSection = section"
          >
            {{ section }}
          </button>
        </nav>
      </aside>

      <div class="settings-stack">
        <section class="settings-card">
          <h2>Workspace details</h2>
          <p>These details appear in replies, the help center, and customer notifications.</p>
          <div class="form-grid">
            <div class="field">
              <label for="settings-workspace-name">Workspace name</label>
              <input id="settings-workspace-name" v-model="form.workspaceName" type="text" />
              <span class="help">Used in email headers and the help center.</span>
            </div>
            <div class="field">
              <label for="settings-support-email">Support email</label>
              <input id="settings-support-email" v-model="form.supportEmail" type="email" />
              <span class="help">Replies are sent from this address.</span>
            </div>
            <div class="field">
              <label for="settings-timezone">Default timezone</label>
              <select id="settings-timezone" v-model="form.timezone">
                <option>Sydney (AEST, UTC+10)</option>
                <option>London (GMT, UTC+0)</option>
                <option>New York (EST, UTC−5)</option>
              </select>
            </div>
            <div class="field">
              <label for="settings-language">Default language</label>
              <select id="settings-language" v-model="form.language">
                <option>English</option>
                <option>French</option>
                <option>Japanese</option>
              </select>
            </div>
          </div>
        </section>

        <section class="settings-card">
          <h2>Conversation defaults</h2>
          <p>Set how new conversations are assigned and when agents are alerted.</p>
          <div class="form-grid">
            <div class="field">
              <label for="settings-assignment">Assignment mode</label>
              <select id="settings-assignment" v-model="form.assignment">
                <option>Round robin by capacity</option>
                <option>Unassigned</option>
                <option>Assign to team lead</option>
              </select>
              <span class="help">Applies to conversations arriving after this change.</span>
            </div>
            <div class="field">
              <label for="settings-sla">First reply target</label>
              <select id="settings-sla" v-model="form.slaTarget">
                <option>1 hour</option>
                <option>2 hours</option>
                <option>4 hours</option>
                <option>Business hours only</option>
              </select>
            </div>
            <div class="field full">
              <label for="settings-signature">Default signature</label>
              <textarea id="settings-signature" v-model="form.signature" rows="3" />
              <span class="help">Agents can override this in their own profile.</span>
            </div>
          </div>
        </section>

        <section class="settings-card">
          <h2>Notifications</h2>
          <p>Choose which events reach agents by email and in the app.</p>
          <div v-for="item in notificationItems" :key="item.key" class="switch-row">
            <div>
              <strong>{{ item.title }}</strong>
              <p>{{ item.description }}</p>
            </div>
            <input
              class="settings-switch"
              type="checkbox"
              :checked="form.notifications[item.key]"
              :aria-label="item.title"
              @change="form.notifications[item.key] = $event.target.checked"
            />
          </div>
        </section>

        <div class="form-actions">
          <button class="btn" type="button" @click="discardChanges">Discard changes</button>
          <button class="btn primary" type="button" @click="saveChanges">Save changes</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { useEmitter } from '@main/composables/useEmitter'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents'

defineOptions({ name: 'GeneralSettingForm' })

const sections = ['General', 'Channels', 'Team', 'Automations', 'Notifications', 'Billing']
const activeSection = ref('General')

const notificationItems = [
  {
    key: 'assigned',
    title: 'New conversation assigned',
    description: 'Notify the assignee when a conversation lands in their queue.'
  },
  {
    key: 'sla',
    title: 'SLA approaching',
    description: 'Alert the assignee 30 minutes before the first reply target expires.'
  },
  {
    key: 'customer',
    title: 'Customer replied',
    description: 'Send an email when a customer responds to a closed conversation.'
  },
  {
    key: 'daily',
    title: 'Daily summary',
    description: 'Deliver a short digest of open conversations each morning.'
  }
]

const defaults = {
  workspaceName: 'Northstar Support',
  supportEmail: 'support@northstar.example',
  timezone: 'Sydney (AEST, UTC+10)',
  language: 'English',
  assignment: 'Round robin by capacity',
  slaTarget: '2 hours',
  signature: 'Thanks,\nNorthstar Support',
  notifications: { assigned: true, sla: true, customer: false, daily: true }
}

const clone = (value) => JSON.parse(JSON.stringify(value))
const form = reactive(clone(defaults))
const emitter = useEmitter()

const discardChanges = () => Object.assign(form, clone(defaults))

const saveChanges = () => {
  emitter.emit(EMITTER_EVENTS.SHOW_TOAST, { description: 'Changes saved' })
}
</script>

<style scoped>
.settings-page {
  display: flex;
  min-height: 100%;
  flex-direction: column;
  padding: 10px;
}

.page-title-bar {
  display: flex;
  min-height: 36px;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 10px;
}

.page-title-group {
  display: flex;
  min-width: 0;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 10px;
}

.page-title-group h1 {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
  letter-spacing: -0.025em;
  line-height: 1.2;
}

.page-title-group p {
  margin: 0;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.page-shell-layout {
  display: grid;
  flex: 1;
  grid-template-columns: 345px minmax(0, 1fr);
  gap: 8px;
  min-height: 0;
}

.settings-side {
  align-self: start;
  overflow: hidden;
  border: 1px solid hsl(var(--border));
  border-radius: 0.75rem;
  background: hsl(var(--card));
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-bottom: 1px solid hsl(var(--border));
}

.panel-head h2 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.settings-nav {
  display: grid;
  gap: 3px;
  padding: 6px;
}

.settings-nav button {
  width: 100%;
  padding: 8px 10px;
  border: 0;
  border-radius: 0.5rem;
  background: transparent;
  color: hsl(var(--muted-foreground));
  font-size: 13px;
  font-weight: 600;
  text-align: left;
}

.settings-nav button:hover {
  background: hsl(var(--surface-2));
  color: hsl(var(--ink));
}

.settings-nav button[aria-current='true'] {
  border-radius: 0;
  background: hsl(var(--primary-soft));
  color: hsl(var(--primary-hover));
}

.settings-stack {
  display: grid;
  align-content: start;
  gap: 12px;
  min-height: 0;
  overflow-y: auto;
}

.settings-card {
  padding: 16px;
  border: 1px solid hsl(var(--border));
  border-radius: 0.75rem;
  background: hsl(var(--card));
}

.settings-card h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 600;
}

.settings-card > p {
  margin: 6px 0 18px;
  color: hsl(var(--muted-foreground));
  font-size: 13px;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.field.full {
  grid-column: 1 / -1;
}

.field label {
  display: block;
  margin-bottom: 6px;
  font-size: 13px;
  font-weight: 600;
}

.field input,
.field select,
.field textarea {
  width: 100%;
  min-height: 38px;
  padding: 8px 10px;
  border: 1px solid hsl(var(--border-strong));
  border-radius: 0.5rem;
  background: hsl(var(--card));
  color: hsl(var(--ink));
  font-size: 13px;
}

.field input:focus,
.field select:focus,
.field textarea:focus {
  outline: none;
  border-color: hsl(var(--primary));
  box-shadow: 0 0 0 3px hsl(var(--primary-soft));
}

.field textarea {
  min-height: 78px;
  resize: vertical;
}

.field .help {
  display: block;
  margin-top: 6px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.switch-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 10px 0;
  border-bottom: 1px solid hsl(var(--border));
}

.switch-row:last-child {
  border-bottom: 0;
}

.switch-row strong {
  font-size: 13px;
}

.switch-row p {
  margin: 4px 0 0;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.settings-switch {
  appearance: none;
  position: relative;
  width: 38px;
  height: 22px;
  flex: none;
  border: 1px solid hsl(var(--border-strong));
  border-radius: 999px;
  background: hsl(var(--surface-3));
  cursor: pointer;
  transition:
    background 140ms ease,
    border-color 140ms ease;
}

.settings-switch::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: hsl(var(--card));
  box-shadow: 0 1px 3px rgb(0 0 0 / 20%);
  transition: transform 140ms ease;
}

.settings-switch:checked {
  border-color: hsl(var(--primary));
  background: hsl(var(--primary));
}

.settings-switch:checked::after {
  transform: translateX(16px);
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.btn {
  display: inline-flex;
  min-height: 32px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 0 11px;
  border: 1px solid hsl(var(--border-strong));
  border-radius: 0.5rem;
  background: hsl(var(--card));
  color: hsl(var(--ink-soft));
  font-size: 13px;
  font-weight: 600;
}

.btn:hover {
  background: hsl(var(--surface-2));
}

.btn.primary {
  border-color: hsl(var(--primary));
  background: hsl(var(--primary));
  color: hsl(var(--primary-foreground));
}

.btn.primary:hover {
  background: hsl(var(--primary-hover));
}

@media (max-width: 900px) {
  .page-shell-layout {
    grid-template-columns: 1fr;
  }

  .settings-nav {
    display: flex;
    overflow-x: auto;
  }

  .settings-nav button {
    white-space: nowrap;
  }

  .form-grid {
    grid-template-columns: 1fr;
  }
}
</style>
