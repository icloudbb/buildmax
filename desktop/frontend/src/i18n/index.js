import { createTranslator, mergeMessages } from '@buildmax/gui';
import { chatMessages } from './chat';
import { explorerMessages } from './explorer';
import { filesMessages } from './files';
import { historyMessages } from './history';
import { homeMessages } from './home';
import { jobsMessages } from './jobs';
import { memoryMessages } from './memory';
import { shellMessages } from './shell';
import { loginMessages } from './login';
import { schedulesMessages } from './schedules';
import { issuesMessages } from './issues';
import { launchpadMessages } from './launchpad';
import { needsMeMessages } from './needsMe';

// One file per area, each holding both languages, so a string and its
// translation change together. Terms follow the glossary in
// docs/design/ui-experience-program.md (D5).
export const desktopMessages = mergeMessages(
  shellMessages,
  homeMessages,
  chatMessages,
  explorerMessages,
  filesMessages,
  historyMessages,
  jobsMessages,
  memoryMessages,
  loginMessages,
  schedulesMessages,
  issuesMessages,
  launchpadMessages,
  needsMeMessages,
);

export const { useT, useStableT, translate } = createTranslator(desktopMessages);
