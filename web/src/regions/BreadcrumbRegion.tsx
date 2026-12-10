import { Anchor, Breadcrumbs, Text } from '@mantine/core'
import { Link } from 'react-router-dom'
import { usePage } from '../render/PageView'

export function BreadcrumbRegion() {
  const { page, ws, app } = usePage()
  const crumbs = page.breadcrumb
  return (
    <Breadcrumbs>
      {crumbs.map((c, i) =>
        i === crumbs.length - 1
          ? <Text key={c.page_no} size="sm">{c.title}</Text>
          : <Anchor key={c.page_no} component={Link} to={`/w/${ws}/app/${app}/page/${c.page_no}`} size="sm">{c.title}</Anchor>)}
    </Breadcrumbs>
  )
}
