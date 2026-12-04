// The bundle's entry. Every registration is declared in module.yaml too.
import { defineModule } from '@prusa/connect-ui/slots';

import DeviceCard from './device-card.svelte';
import { holdHost } from './host';
import Page from './page.svelte';
import PrintSection from './print-section.svelte';
import { holdStock } from './stock.svelte';
import './styles.css';

export default defineModule((host) => {
  holdHost(host);
  holdStock(host);

  host.register.page('ji-filager', Page);
  host.register.deviceCard('ji-filager', DeviceCard);
  host.register.printSection('ji-filager', PrintSection);
});
