/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { Row } from './Row';
import { Heading } from './Heading';

interface BrandProps {
  name: string;
  logo: string;
  label: string;
  onClick: () => void;
}

export function Brand({ name, logo, label, onClick }: BrandProps) {
  return (
    <div className="brand" role="button" aria-label={label} onClick={onClick}>
      <Row items="center" gap={4} fullWidth={false}>
        <img src={logo} alt="" className="brand-logo" />
        <Heading level={1} noMargin>
          {name}
        </Heading>
      </Row>
    </div>
  );
}
