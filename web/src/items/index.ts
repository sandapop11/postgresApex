// Importing this module registers every built-in item type.
import { registerItem } from '../render/registry'
import { CheckboxGroupItem, MultiSelectItem, RadioItem, SelectItem } from './ChoiceItems'
import { DateItem } from './DateItem'
import { FileItem } from './FileItem'
import { NumberItem } from './NumberItem'
import { PopupLovItem } from './PopupLovItem'
import { CheckboxItem, DisplayImageItem, DisplayOnlyItem, PasswordItem, SwitchItem, TextItem, TextareaItem } from './simple'

const Hidden = () => null

registerItem('hidden', Hidden)
registerItem('text', TextItem)
registerItem('number', NumberItem)
registerItem('date', DateItem)
registerItem('select', SelectItem)
registerItem('popup_lov', PopupLovItem)
registerItem('radio', RadioItem)
registerItem('checkbox', CheckboxItem)
registerItem('checkbox_group', CheckboxGroupItem)
registerItem('multi_select', MultiSelectItem)
registerItem('switch', SwitchItem)
registerItem('textarea', TextareaItem)
registerItem('display_only', DisplayOnlyItem)
registerItem('password', PasswordItem)
registerItem('file', FileItem)
registerItem('display_image', DisplayImageItem)
