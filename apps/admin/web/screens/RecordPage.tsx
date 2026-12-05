import { useParams } from 'react-router';
import { RecordView } from '../components/RecordView';
import type { Me } from '../lib';

export function RecordPage({ me }: { me: Me }) {
  const { et, id } = useParams();
  return <div className="page page-record"><RecordView me={me} et={Number(et)} id={Number(id)} variant="page" /></div>;
}
