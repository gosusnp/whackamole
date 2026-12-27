/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState } from 'preact/hooks';
import { TASK_TYPES, TASK_STATUSES, STATUS_LABELS } from '../types';
import { Card } from '../components/ui/Card';
import { Columns, Column } from '../components/ui/Columns';
import { Tabs } from '../components/ui/Tabs';
import { StepList } from '../components/ui/StepList';
import { Popover } from '../components/ui/Popover';
import { ToggleGroup } from '../components/ui/ToggleGroup';
import { RemovableChip } from '../components/ui/RemovableChip';
import { ConfirmRemoveButton } from '../components/ui/ConfirmRemoveButton';
import { Heading } from '../components/ui/Heading';
import { Text } from '../components/ui/Text';
import { Row } from '../components/ui/Row';
import { Grid } from '../components/ui/Grid';
import { Page } from '../components/ui/Page';
import { Brand } from '../components/ui/Brand';
import { Spacer } from '../components/ui/Spacer';
import { EmptyState } from '../components/ui/EmptyState';
import { Button } from '../components/ui/Button';
import { Badge } from '../components/ui/Badge';
import { Disclosure } from '../components/ui/Disclosure';
import { Field } from '../components/ui/Field';
import { CopyableValue } from '../components/ui/CopyableValue';

export function DesignElements() {
  const [toggleValue, setToggleValue] = useState('left');
  const [chips, setChips] = useState<string[]>(['one']);

  const [isDisclosed, setIsDisclosed] = useState(false);

  const tabItems = [
    {
      id: 'tab1',
      label: 'Layout',
      content: (
        <Columns>
          <Column>
            <Card title="Column 1">
              <Text>This is the first column in a flexible layout.</Text>
            </Card>
          </Column>
          <Column>
            <Card title="Column 2">
              <Text>This is the second column in a flexible layout.</Text>
            </Card>
          </Column>
        </Columns>
      ),
    },
    {
      id: 'tab2',
      label: 'Interactive',
      content: (
        <Columns vertical>
          <Column>
            <Card title="Toggle Chips">
              <ToggleGroup
                type="multiple"
                items={[
                  { value: 'one', label: 'one' },
                  { value: 'two', label: 'two' },
                  { value: 'three', label: 'three' },
                ]}
                value={chips}
                label="Example"
                onValueChange={setChips}
              />
            </Card>
          </Column>
          <Column>
            <Card title="Removable Chip">
              <Row>
                <RemovableChip label="bug" value="bug" onRemove={() => {}} />
                <RemovableChip label="REVIEW" value="review" onRemove={() => {}} />
              </Row>
            </Card>
          </Column>
          <Column>
            <Card title="Confirm Remove Button">
              <Row>
                <ConfirmRemoveButton name="example" disabled={false} onRemove={() => {}} />
              </Row>
            </Card>
          </Column>
          <Column>
            <Card title="Popover & Toggle Group">
              <Row>
                <Text>Current Value: {toggleValue}</Text>
                <Popover trigger={<Button variant="secondary">Open Menu</Button>}>
                  <Columns vertical gap={2}>
                    <Text small muted>
                      Select an option:
                    </Text>
                    <ToggleGroup
                      label="Alignment"
                      value={toggleValue}
                      onValueChange={setToggleValue}
                      items={[
                        { value: 'left', label: 'Left' },
                        { value: 'center', label: 'Center' },
                        { value: 'right', label: 'Right' },
                      ]}
                    />
                  </Columns>
                </Popover>
              </Row>
            </Card>
          </Column>
        </Columns>
      ),
    },
    {
      id: 'tab3',
      label: 'Task Types',
      content: (
        <Grid columns={3}>
          {TASK_TYPES.map((type) => (
            <Card
              key={type}
              title={`${type.toUpperCase()} Card`}
              className={`card-type-container card-type-${type}`}
            >
              <Text>
                This card showcases the {type} category with a high-signal vertical anchoring bar
                and a subtle gradient wash.
              </Text>
            </Card>
          ))}
        </Grid>
      ),
    },
    {
      id: 'tab4',
      label: 'Statuses',
      content: (
        <Columns vertical>
          <Column>
            <Row>
              {TASK_STATUSES.map((status) => (
                <Button key={status} variant="ghost" className={`badge-status-${status}`}>
                  {STATUS_LABELS[status]}
                </Button>
              ))}
            </Row>

            <Heading level={2}>Terminal State Recession</Heading>
            <Grid>
              <Card title="Active Task" className="card-type-container card-type-feat">
                <Text>This is an active task (100% opacity).</Text>
              </Card>
              <Card
                title="Completed Task"
                className="card-type-container card-type-feat card-recession"
              >
                <Text>This is a completed task (85% opacity).</Text>
              </Card>
            </Grid>
          </Column>
        </Columns>
      ),
    },
    {
      id: 'tab5',
      label: 'Page',
      content: (
        <Columns vertical>
          <Row>
            <Brand name="whackAmole" logo="/favicon.png" label="Example brand" onClick={() => {}} />
            <Spacer />
            <Text muted>Spacer pushes this to the end.</Text>
          </Row>
          <EmptyState message="Nothing here yet.">
            <Button>Add something</Button>
          </EmptyState>
        </Columns>
      ),
    },
    {
      id: 'tab6',
      label: 'Disclosure',
      content: (
        <Columns vertical>
          <Row gap={2}>
            <Badge>badge</Badge>
            <Badge fit>fits its text</Badge>
            <Badge fit strong>
              strong
            </Badge>
          </Row>
          <CopyableValue value="0f8e2c1a-1234-5678-9abc-def012345678" label="Copy example" />
          <Disclosure
            open={isDisclosed}
            onToggle={() => setIsDisclosed(!isDisclosed)}
            summary="One line that opens to show more"
            className="finding-blocker"
          >
            <Field label="Label">A value under its label.</Field>
          </Disclosure>
          <StepList
            items={[
              { id: 'note', label: 'Something noted along the way', state: 'note' },
              { id: '1', label: 'A finished step', state: 'done' },
              { id: '2', label: 'The step under way', state: 'doing' },
              { id: '3', label: 'A step still to do', state: 'todo' },
              { id: '4', label: 'A finished step with something open', state: 'attention' },
            ]}
          />
          <Tabs
            compact
            label="Compact example"
            items={[
              { id: 'one', label: 'Compact', content: <Text>Tabs for use within a card.</Text> },
              { id: 'two', label: 'Tabs', content: <Text>Second tab.</Text> },
            ]}
          />
        </Columns>
      ),
    },
  ];

  return (
    <Page plain>
      <Heading level={1}>Gold Standard Elements</Heading>
      <Tabs items={tabItems} />
    </Page>
  );
}
